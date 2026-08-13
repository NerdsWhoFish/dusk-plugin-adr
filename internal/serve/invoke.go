package serve

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/github"
)

// written is one file a proposal puts on its branch.
type written struct {
	path    string
	content []byte
}

// proposal is one change: the files it writes, the branch they go on, and what
// it asks Dusk to run after it. No files means there was nothing to do.
type proposal struct {
	branch  string
	message string
	body    string
	files   []written

	says string
	then []*duskv1alpha1.Next
}

// DryRun says what would happen. It plans exactly what Invoke plans and stops
// before writing, so a preview cannot describe a different change.
func (s *Server) DryRun(ctx context.Context, request *duskv1alpha1.DryRunRequest) (*duskv1alpha1.DryRunResponse, error) {
	settings, fieldErrors := readConfig(request.GetConfig())
	if len(fieldErrors) > 0 {
		return &duskv1alpha1.DryRunResponse{Supported: false, Summary: "this plugin is not configured"}, nil
	}

	if request.GetAction() == ActionCheck {
		return &duskv1alpha1.DryRunResponse{
			Supported: true, Summary: "read the records and report what breaks the rules, changing nothing",
		}, nil
	}

	plan, err := s.plan(ctx, settings, request.GetAction(), request.GetRef(), request.GetParams().AsMap())
	if err != nil {
		return &duskv1alpha1.DryRunResponse{Supported: true, Summary: err.Error()}, nil
	}

	return &duskv1alpha1.DryRunResponse{
		Supported: true,
		Summary:   plan.says,
		Detail:    detail(map[string]any{"branch": plan.branch, "files": paths(plan.files)}),
	}, nil
}

// Invoke runs one action against the repository the host resolved.
func (s *Server) Invoke(ctx context.Context, request *duskv1alpha1.InvokeRequest) (*duskv1alpha1.InvokeResponse, error) {
	settings, fieldErrors := readConfig(request.GetConfig())
	if len(fieldErrors) > 0 {
		return nil, status.Errorf(codes.InvalidArgument, "incomplete configuration: %v", fieldErrors)
	}

	if request.GetAction() == ActionCheck {
		return s.report(ctx, settings, request.GetRef())
	}

	plan, err := s.plan(ctx, settings, request.GetAction(), request.GetRef(), request.GetParams().AsMap())
	if err != nil {
		return refused(err), nil
	}
	return s.apply(ctx, settings, plan)
}

// Status has nothing to poll. Every action here finishes inside one call,
// because a commit and a pull request are both synchronous.
func (s *Server) Status(context.Context, *duskv1alpha1.StatusRequest) (*duskv1alpha1.StatusResponse, error) {
	return nil, status.Error(codes.Unimplemented,
		"this plugin runs nothing asynchronously, so there is no handle to poll")
}

func (s *Server) plan(ctx context.Context, settings Settings, action, ref string, params map[string]any) (*proposal, error) {
	switch action {
	case ActionAdd:
		return s.planAdd(ctx, settings, params)
	case ActionSupersede:
		return s.planSupersede(ctx, settings, ref, params)
	case ActionAmend:
		return s.planAmend(ctx, settings, ref, params)
	case ActionRetire:
		return s.planRetire(ctx, settings, ref, params)
	case ActionReindex:
		return s.planReindex(ctx, settings, params)
	}
	return nil, fmt.Errorf("this plugin has no action named %q", action)
}

func (s *Server) planAdd(ctx context.Context, settings Settings, params map[string]any) (*proposal, error) {
	seen, err := s.load(ctx, settings, "")
	if err != nil {
		return nil, err
	}

	draft, err := draftFrom(params, seen.log.Next(), s.today())
	if err != nil {
		return nil, err
	}
	filePath := settings.Directory + "/" + draft.FileName()

	return &proposal{
		branch:  "adr/" + strings.TrimSuffix(draft.FileName(), ".md"),
		message: fmt.Sprintf("docs(adr): add ADR-%04d, %s", draft.Number, draft.Title),
		body:    proposalBody("Adds", draft.Number, draft.Title, text(params, "summary")),
		files:   []written{{path: filePath, content: []byte(draft.Render())}},
		says:    fmt.Sprintf("write %s as ADR-%04d and open it for review", filePath, draft.Number),

		// The ref is left empty so the step targets this same log, and the
		// summary travels with it because only this call knows it.
		then: []*duskv1alpha1.Next{{
			Action: ActionReindex,
			Params: detail(map[string]any{
				"branch":    "adr/" + strings.TrimSuffix(draft.FileName(), ".md"),
				"summaries": map[string]any{strconv.Itoa(draft.Number): text(params, "summary")},
			}),
		}},
	}, nil
}

func (s *Server) planSupersede(ctx context.Context, settings Settings, ref string, params map[string]any) (*proposal, error) {
	seen, replaced, err := s.record(ctx, settings, ref)
	if err != nil {
		return nil, err
	}

	draft, err := draftFrom(params, seen.log.Next(), s.today())
	if err != nil {
		return nil, err
	}
	draft.Supersedes = []adr.Reference{{Number: replaced.Number, File: replaced.FileName()}}

	successor := adr.Reference{Number: draft.Number, File: draft.FileName()}
	rewritten, err := adr.ReplaceStatus(replaced.Body,
		adr.SupersededStatus(successor, text(params, "scope"), text(params, "note")))
	if err != nil {
		return nil, err
	}

	filePath := settings.Directory + "/" + draft.FileName()
	branch := fmt.Sprintf("adr/%04d-supersedes-%04d", draft.Number, replaced.Number)

	return &proposal{
		branch:  branch,
		message: fmt.Sprintf("docs(adr): supersede ADR-%04d with ADR-%04d", replaced.Number, draft.Number),
		body:    proposalBody("Supersedes ADR-"+pad(replaced.Number)+" with", draft.Number, draft.Title, text(params, "summary")),
		files: []written{
			{path: filePath, content: []byte(draft.Render())},
			{path: replaced.Path, content: []byte(rewritten)},
		},
		says: fmt.Sprintf("write %s as ADR-%04d, mark ADR-%04d superseded and keep it, then open it for review",
			filePath, draft.Number, replaced.Number),
		then: []*duskv1alpha1.Next{{
			Ref:    seen.log.LogRef(settings.Namespace),
			Action: ActionReindex,
			Params: detail(map[string]any{
				"branch":    branch,
				"summaries": map[string]any{strconv.Itoa(draft.Number): text(params, "summary")},
			}),
		}},
	}, nil
}

func (s *Server) planAmend(ctx context.Context, settings Settings, ref string, params map[string]any) (*proposal, error) {
	_, record, err := s.record(ctx, settings, ref)
	if err != nil {
		return nil, err
	}

	summary, body := text(params, "summary"), text(params, "body")
	if summary == "" || body == "" {
		return nil, errors.New("an amendment needs a summary and a body: a correction nobody can weigh is not disclosed")
	}

	amended := adr.AppendAmendment(record.Body, s.today(), summary, body)
	amended, err = adr.ReplaceStatus(amended, adr.MarkAmended(record.StatusText))
	if err != nil {
		return nil, err
	}

	return &proposal{
		branch:  fmt.Sprintf("adr/%04d-amended-%s", record.Number, strings.ReplaceAll(s.today(), "-", "")),
		message: fmt.Sprintf("docs(adr): amend ADR-%04d, %s", record.Number, summary),
		body:    proposalBody("Amends", record.Number, record.Title, summary),
		files:   []written{{path: record.Path, content: []byte(amended)}},
		says:    fmt.Sprintf("add a dated amendment to ADR-%04d and mark its status, leaving the decision alone", record.Number),
	}, nil
}

func (s *Server) planRetire(ctx context.Context, settings Settings, ref string, params map[string]any) (*proposal, error) {
	seen, record, err := s.record(ctx, settings, ref)
	if err != nil {
		return nil, err
	}

	reason := text(params, "reason")
	if reason == "" {
		return nil, errors.New("retiring needs a reason: a dead rule with no explanation is worse than a stale one")
	}

	retired, err := adr.ReplaceStatus(record.Body, adr.RetiredStatus(s.today(), reason))
	if err != nil {
		return nil, err
	}
	branch := fmt.Sprintf("adr/%04d-retired", record.Number)

	return &proposal{
		branch:  branch,
		message: fmt.Sprintf("docs(adr): retire ADR-%04d", record.Number),
		body:    proposalBody("Retires", record.Number, record.Title, reason),
		files:   []written{{path: record.Path, content: []byte(retired)}},
		says: fmt.Sprintf("mark ADR-%04d retired and keep the file, so what it rejected stays on the record",
			record.Number),
		then: []*duskv1alpha1.Next{{
			Ref: seen.log.LogRef(settings.Namespace), Action: ActionReindex,
			Params: detail(map[string]any{"branch": branch}),
		}},
	}, nil
}

func (s *Server) planReindex(ctx context.Context, settings Settings, params map[string]any) (*proposal, error) {
	branch := text(params, "branch")

	seen, err := s.load(ctx, settings, branch)
	if err != nil {
		return nil, err
	}

	rows := seen.log.Rows(summaries(params))
	if seen.log.Index.Found && sameRows(rows, seen.log.Index.Rows) {
		return &proposal{says: "the index already lists every record, so there is nothing to write"}, nil
	}

	if branch == "" {
		branch = "adr/index-" + strings.ReplaceAll(s.today(), "-", "")
	}
	return &proposal{
		branch:  branch,
		message: "docs(adr): update the decision index",
		body:    "Rewrites the index table from the records it lists.\n",
		files:   []written{{path: settings.IndexPath(), content: []byte(seen.log.Index.Render(rows))}},
		says:    fmt.Sprintf("rewrite the table in %s so it lists all %d records", settings.IndexPath(), len(rows)),
	}, nil
}

// apply commits a proposal and opens it for review. Each file is its own
// commit, which is why they share a branch: the branch is the change.
func (s *Server) apply(ctx context.Context, settings Settings, plan *proposal) (*duskv1alpha1.InvokeResponse, error) {
	if len(plan.files) == 0 {
		return &duskv1alpha1.InvokeResponse{Done: true, Ok: true, Message: plan.says}, nil
	}

	client := s.connect()(settings)
	base, err := s.branchOf(ctx, client, settings)
	if err != nil {
		return refused(err), nil
	}
	baseSHA, err := client.Head(ctx, base)
	if err != nil {
		return refused(err), nil
	}

	if err := ensureBranch(ctx, client, plan.branch, baseSHA); err != nil {
		return refused(err), nil
	}
	for _, file := range plan.files {
		if err := write(ctx, client, plan, file); err != nil {
			return refused(err), nil
		}
	}

	pull, err := open(ctx, client, plan, base)
	if err != nil {
		return refused(err), nil
	}

	return &duskv1alpha1.InvokeResponse{
		Done: true, Ok: true,
		Message: fmt.Sprintf("%s. Nothing is in the catalog until %s is merged", plan.says, pull.HTMLURL),
		Detail: detail(map[string]any{
			"branch": plan.branch, "files": paths(plan.files),
			"pull_request": pull.HTMLURL, "number": pull.Number,
		}),
		// No Changed: a proposal has not touched the branch the catalog reads.
		Then: plan.then,
	}, nil
}

func ensureBranch(ctx context.Context, client Repository, branch, from string) error {
	if _, err := client.Head(ctx, branch); err == nil {
		return nil
	} else if !errors.Is(err, github.ErrNotFound) {
		return err
	}
	return client.CreateBranch(ctx, branch, from)
}

func write(ctx context.Context, client Repository, plan *proposal, file written) error {
	_, sha, err := client.File(ctx, file.path, plan.branch)
	if err != nil && !errors.Is(err, github.ErrNotFound) {
		return err
	}
	return client.Write(ctx, github.Commit{
		Path: file.path, Content: file.content, Message: plan.message, Branch: plan.branch, SHA: sha,
	})
}

// open reuses the pull request already covering this branch, so the second step
// of one change adds a commit rather than opening a second proposal.
func open(ctx context.Context, client Repository, plan *proposal, base string) (*github.PullRequest, error) {
	pull, err := client.OpenFor(ctx, plan.branch)
	if err != nil {
		return nil, err
	}
	if pull != nil {
		return pull, nil
	}
	return client.Propose(ctx, github.Proposal{
		Title: plan.message, Body: plan.body, Head: plan.branch, Base: base,
	})
}

// report runs the conformance check. It writes nothing, so it is the one action
// that is safe against a repository nobody agreed to let this touch.
func (s *Server) report(ctx context.Context, settings Settings, ref string) (*duskv1alpha1.InvokeResponse, error) {
	seen, err := s.load(ctx, settings, "")
	if err != nil {
		return refused(err), nil
	}

	findings := seen.log.Check()
	about := "every record"

	if number, numbered := adr.NumberFromRef(ref); numbered == nil {
		record := seen.log.Find(number)
		if record == nil {
			return refused(fmt.Errorf("no record is numbered %04d", number)), nil
		}
		findings = seen.log.CheckRecord(record)
		about = fmt.Sprintf("ADR-%04d", number)
	}

	said := fmt.Sprintf("%s breaks none of the rules", about)
	if len(findings) > 0 {
		said = fmt.Sprintf("%s breaks %d of them: %s", about, len(findings), joinSays(findings))
	}

	return &duskv1alpha1.InvokeResponse{
		Done: true, Ok: true, Message: said,
		Detail: detail(map[string]any{"problems": len(findings), "findings": asFindings(findings)}),
	}, nil
}

func (s *Server) record(ctx context.Context, settings Settings, ref string) (*view, *adr.Record, error) {
	number, err := adr.NumberFromRef(ref)
	if err != nil {
		return nil, nil, err
	}

	seen, err := s.load(ctx, settings, "")
	if err != nil {
		return nil, nil, err
	}

	record := seen.log.Find(number)
	if record == nil {
		return nil, nil, fmt.Errorf("no record is numbered %04d in %s", number, settings.Directory)
	}
	return seen, record, nil
}

func (s *Server) today() string { return s.now().Format("2006-01-02") }

func draftFrom(params map[string]any, number int, date string) (adr.Draft, error) {
	draft := adr.Draft{
		Number:   number,
		Title:    text(params, "title"),
		Date:     date,
		State:    stateFrom(text(params, "status")),
		Context:  text(params, "context"),
		Options:  texts(params, "options"),
		Chosen:   whole(params, "chosen"),
		Decision: text(params, "decision"),
		Good:     texts(params, "good"),
		Bad:      texts(params, "bad"),
		Rejected: texts(params, "rejected"),
	}

	// Enforced here rather than only in the schema, because the schema is a
	// description and this is the thing that refuses.
	switch {
	case draft.Title == "":
		return draft, errors.New("a record needs a title")
	case text(params, "summary") == "":
		return draft, errors.New("a record needs a one line summary, which is what the index lists")
	case draft.Context == "":
		return draft, errors.New("a record needs a context: what was the problem")
	case draft.Decision == "":
		return draft, errors.New("a record needs a decision")
	case len(draft.Options) < 2:
		return draft, errors.New("a record needs at least two considered options, or nothing was decided")
	case len(draft.Bad) == 0:
		return draft, errors.New("a record needs its bad consequences: one with no downsides has not been thought through")
	case len(draft.Rejected) == 0:
		return draft, errors.New("a record needs to say why the options it rejected lost, which is the part that stops the argument being had again")
	}
	return draft, nil
}

func stateFrom(said string) adr.State {
	if strings.EqualFold(said, string(adr.Proposed)) {
		return adr.Proposed
	}
	return adr.Accepted
}

func proposalBody(verb string, number int, title, summary string) string {
	return fmt.Sprintf("%s ADR-%04d, %s.\n\n%s\n", verb, number, title, summary)
}

func summaries(params map[string]any) map[int]string {
	written := map[int]string{}
	held, _ := params["summaries"].(map[string]any)

	for name, value := range held {
		number, err := strconv.Atoi(strings.TrimLeft(name, "0"))
		said, ok := value.(string)
		if err == nil && ok {
			written[number] = said
		}
	}
	return written
}

func sameRows(a, b []adr.Row) bool {
	if len(a) != len(b) {
		return false
	}
	for at := range a {
		if a[at] != b[at] {
			return false
		}
	}
	return true
}

func refused(err error) *duskv1alpha1.InvokeResponse {
	return &duskv1alpha1.InvokeResponse{Done: true, Ok: false, Message: err.Error()}
}

func paths(files []written) []any {
	out := make([]any, 0, len(files))
	for _, file := range files {
		out = append(out, file.path)
	}
	return out
}

func asFindings(findings []adr.Finding) []any {
	out := make([]any, 0, len(findings))
	for _, finding := range findings {
		out = append(out, map[string]any{
			"rule": string(finding.Rule), "number": finding.Number,
			"path": finding.Path, "says": finding.Says,
		})
	}
	return out
}

func joinSays(findings []adr.Finding) string {
	said := make([]string, 0, len(findings))
	for _, finding := range findings {
		said = append(said, finding.String())
	}
	sort.Strings(said)
	return strings.Join(said, "; ")
}

func detail(fields map[string]any) *structpb.Struct {
	built, err := structpb.NewStruct(fields)
	if err != nil {
		return nil
	}
	return built
}

func text(params map[string]any, name string) string {
	said, _ := params[name].(string)
	return strings.TrimSpace(said)
}

func texts(params map[string]any, name string) []string {
	held, _ := params[name].([]any)

	out := make([]string, 0, len(held))
	for _, value := range held {
		if said, ok := value.(string); ok && strings.TrimSpace(said) != "" {
			out = append(out, strings.TrimSpace(said))
		}
	}
	return out
}

func whole(params map[string]any, name string) int {
	switch held := params[name].(type) {
	case float64:
		return int(held)
	case int:
		return held
	}
	return 0
}

func pad(number int) string { return fmt.Sprintf("%04d", number) }
