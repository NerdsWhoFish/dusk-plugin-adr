// Package github reads and writes one repository over the GitHub API.
//
// Dusk runs as a container and does not clone anything, so a working tree is
// not available to a plugin and the API is the whole of the write path.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is GitHub's API. Overridable so tests need no network.
const DefaultBaseURL = "https://api.github.com"

// ErrNotFound separates "there is no such file" from "the call failed", which
// is the difference between creating a file and giving up.
var ErrNotFound = errors.New("github: not found")

// Repository names what is being read and written.
type Repository struct {
	Owner string
	Name  string
}

func (r Repository) String() string { return r.Owner + "/" + r.Name }

// ParseRepository reads the owner/name form a person types.
func ParseRepository(text string) (Repository, error) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(text), "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Repository{}, fmt.Errorf("github: %q is not owner/name", text)
	}
	return Repository{Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git")}, nil
}

// Client talks to one repository. Every method states its call count, because
// one hourly budget is shared across every repository a token can see.
type Client struct {
	Repository Repository

	// Token is a fine grained token with contents and pull request write.
	// Reading a public repository works without one, at a lower rate limit.
	Token string

	BaseURL string
	HTTP    *http.Client
}

func (c *Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimSuffix(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (c *Client) url(format string, args ...any) string {
	return c.base() + "/repos/" + c.Repository.Owner + "/" + c.Repository.Name + fmt.Sprintf(format, args...)
}

// Repo is what the API says about the repository itself. One call.
type Repo struct {
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
	Private       bool   `json:"private"`
}

// Repository reads the repository, which is how the default branch is known
// rather than assumed. One call.
func (c *Client) Repo(ctx context.Context) (*Repo, error) {
	repo := &Repo{}
	if err := c.do(ctx, http.MethodGet, c.url(""), nil, repo); err != nil {
		return nil, err
	}
	return repo, nil
}

type refResponse struct {
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

// Head resolves a branch to the commit it points at. One call, and the one that
// makes an unchanged repository cost nothing else.
func (c *Client) Head(ctx context.Context, branch string) (string, error) {
	answer := &refResponse{}
	if err := c.do(ctx, http.MethodGet, c.url("/git/ref/heads/%s", url.PathEscape(branch)), nil, answer); err != nil {
		return "", err
	}
	if answer.Object.SHA == "" {
		return "", fmt.Errorf("github: %s has no branch %q", c.Repository, branch)
	}
	return answer.Object.SHA, nil
}

type contentsResponse struct {
	SHA      string `json:"sha"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

// File reads one file at a ref, returning the blob sha a write has to present.
// One call.
func (c *Client) File(ctx context.Context, filePath, ref string) ([]byte, string, error) {
	answer := &contentsResponse{}
	address := c.url("/contents/%s?ref=%s", escapePath(filePath), url.QueryEscape(ref))

	if err := c.do(ctx, http.MethodGet, address, nil, answer); err != nil {
		return nil, "", err
	}

	body, err := decode(answer)
	if err != nil {
		return nil, "", err
	}
	return body, answer.SHA, nil
}

// CreateBranch points a new branch at a commit. One call.
func (c *Client) CreateBranch(ctx context.Context, name, from string) error {
	body := map[string]string{"ref": "refs/heads/" + name, "sha": from}
	return c.do(ctx, http.MethodPost, c.url("/git/refs"), body, nil)
}

// Commit is one file written to one branch.
type Commit struct {
	Path    string
	Content []byte
	Message string
	Branch  string

	// SHA is the blob being replaced. Empty creates the file, and GitHub
	// rejects an update that does not present it.
	SHA string
}

// Write commits one file. One call, and one commit, which is why files
// belonging to one change go on a branch rather than straight on main.
func (c *Client) Write(ctx context.Context, commit Commit) error {
	body := map[string]any{
		"message": commit.Message,
		"content": encode(commit.Content),
		"branch":  commit.Branch,
	}
	if commit.SHA != "" {
		body["sha"] = commit.SHA
	}
	return c.do(ctx, http.MethodPut, c.url("/contents/%s", escapePath(commit.Path)), body, nil)
}

// PullRequest is a proposal a person reviews.
type PullRequest struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
	State   string `json:"state"`
}

// Proposal is what to open.
type Proposal struct {
	Title string
	Body  string
	Head  string
	Base  string
}

// Propose opens a pull request. One call.
func (c *Client) Propose(ctx context.Context, proposal Proposal) (*PullRequest, error) {
	body := map[string]string{
		"title": proposal.Title, "body": proposal.Body,
		"head": proposal.Head, "base": proposal.Base,
	}

	opened := &PullRequest{}
	if err := c.do(ctx, http.MethodPost, c.url("/pulls"), body, opened); err != nil {
		return nil, err
	}
	return opened, nil
}

// OpenFor finds the pull request already open for a branch, so a second step in
// one change adds a commit rather than opening a second proposal. One call.
func (c *Client) OpenFor(ctx context.Context, branch string) (*PullRequest, error) {
	var open []PullRequest
	address := c.url("/pulls?state=open&head=%s", url.QueryEscape(c.Repository.Owner+":"+branch))

	if err := c.do(ctx, http.MethodGet, address, nil, &open); err != nil {
		return nil, err
	}
	if len(open) == 0 {
		return nil, nil
	}
	return &open[0], nil
}

// Link is where a file is read in a browser.
func (c *Client) Link(filePath, ref string) string {
	return fmt.Sprintf("https://github.com/%s/blob/%s/%s", c.Repository, ref, filePath)
}

func (c *Client) do(ctx context.Context, method, address string, body, into any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("github: %s %s: %w", method, address, err)
		}
		reader = strings.NewReader(string(encoded))
	}

	request, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return fmt.Errorf("github: %s %s: %w", method, address, err)
	}
	c.sign(request)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.client().Do(request)
	if err != nil {
		return fmt.Errorf("github: %s %s: %w", method, address, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode >= 300 {
		return statusError(method, address, response)
	}
	if into == nil {
		return nil
	}

	if err := json.NewDecoder(response.Body).Decode(into); err != nil {
		return fmt.Errorf("github: %s %s: reading the answer: %w", method, address, err)
	}
	return nil
}

func (c *Client) sign(request *http.Request) {
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		request.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

// statusError carries GitHub's own message. It names the field that is wrong,
// which is more use than the status code alone.
func statusError(method, address string, response *http.Response) error {
	var said struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
			Field   string `json:"field"`
		} `json:"errors"`
	}
	_ = json.NewDecoder(response.Body).Decode(&said)

	detail := said.Message
	for _, problem := range said.Errors {
		if problem.Message != "" {
			detail += ": " + problem.Message
		} else if problem.Field != "" {
			detail += ": " + problem.Field
		}
	}
	if strings.TrimSpace(detail) == "" {
		detail = response.Status
	}

	failed := fmt.Errorf("github: %s %s: %s (%d)", method, address, detail, response.StatusCode)
	if response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %w", ErrNotFound, failed)
	}
	return failed
}

func escapePath(filePath string) string {
	parts := strings.Split(filePath, "/")
	for at := range parts {
		parts[at] = url.PathEscape(parts[at])
	}
	return strings.Join(parts, "/")
}
