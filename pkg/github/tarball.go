package github

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
)

// The caps on an extraction. A tarball is attacker influenced the moment the
// token can reach a repository somebody else writes to.
const (
	maxArchive = 64 << 20
	maxFile    = 1 << 20
	maxFiles   = 4096
)

// Tree is the files read out of one commit, keyed by their path in the
// repository.
type Tree map[string][]byte

// Files downloads a commit as a tarball and keeps what is under directory. One
// call, and the whole repository crosses the wire. A listing plus a call per
// file is 46 calls against the corpus this was built on, rather than this one.
func (c *Client) Files(ctx context.Context, ref, directory, suffix string) (Tree, error) {
	body, err := c.download(ctx, c.url("/tarball/%s", ref))
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()

	return extract(body, directory, suffix)
}

// download follows GitHub's redirect by hand. Go drops the Authorization
// header across a redirect to another host, and the archive is served from one.
func (c *Client) download(ctx context.Context, address string) (io.ReadCloser, error) {
	client := *c.client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	for hop := 0; hop < 5; hop++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil, fmt.Errorf("github: fetching %s: %w", address, err)
		}
		c.sign(request)

		response, err := client.Do(request)
		if err != nil {
			return nil, fmt.Errorf("github: fetching %s: %w", address, err)
		}

		switch {
		case response.StatusCode >= 300 && response.StatusCode < 400:
			next := response.Header.Get("Location")
			_ = response.Body.Close()
			if next == "" {
				return nil, fmt.Errorf("github: %s redirected without saying where", address)
			}
			address = next
		case response.StatusCode >= 400:
			defer func() { _ = response.Body.Close() }()
			return nil, statusError(http.MethodGet, address, response)
		default:
			return response.Body, nil
		}
	}
	return nil, fmt.Errorf("github: %s redirected more than five times", address)
}

// extract reads the archive, keeping only what was asked for. A tarball carries
// one top level directory named after the commit, which is stripped.
func extract(body io.Reader, directory, suffix string) (Tree, error) {
	unzipped, err := gzip.NewReader(io.LimitReader(body, maxArchive))
	if err != nil {
		return nil, fmt.Errorf("github: the archive is not gzip: %w", err)
	}
	defer func() { _ = unzipped.Close() }()

	want := strings.Trim(directory, "/")
	tree := Tree{}
	archive := tar.NewReader(unzipped)

	for len(tree) <= maxFiles {
		header, err := archive.Next()
		if err == io.EOF {
			return tree, nil
		}
		if err != nil {
			return nil, fmt.Errorf("github: reading the archive: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}

		name, ok := strip(header.Name)
		if !ok || !kept(name, want, suffix) {
			continue
		}

		content, err := io.ReadAll(io.LimitReader(archive, maxFile))
		if err != nil {
			return nil, fmt.Errorf("github: reading %s: %w", name, err)
		}
		tree[name] = content
	}
	return nil, fmt.Errorf("github: the archive holds more than %d files", maxFiles)
}

// strip removes the archive's top level directory and refuses anything that
// climbs out of it.
func strip(name string) (string, bool) {
	cleaned := path.Clean(name)
	if strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "..") {
		return "", false
	}

	at := strings.IndexByte(cleaned, '/')
	if at < 0 {
		return "", false
	}
	return cleaned[at+1:], true
}

func kept(name, directory, suffix string) bool {
	if directory != "" && path.Dir(name) != directory {
		return false
	}
	return suffix == "" || strings.HasSuffix(name, suffix)
}

func encode(content []byte) string { return base64.StdEncoding.EncodeToString(content) }

// decode reads what the contents endpoint returns, which wraps its base64 at
// column 60 and is therefore not what a plain decoder accepts.
func decode(answer *contentsResponse) ([]byte, error) {
	if answer.Encoding != "" && answer.Encoding != "base64" {
		return nil, fmt.Errorf("github: the file came back as %q, not base64", answer.Encoding)
	}

	cleaned := strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(answer.Content)
	content, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return nil, fmt.Errorf("github: the file did not decode: %w", err)
	}
	return content, nil
}
