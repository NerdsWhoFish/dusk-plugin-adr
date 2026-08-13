package serve

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
)

// Answer is what an action hands back. Documents are files the caller writes;
// this plugin opens none of them.
type Answer struct {
	Says      string         `json:"says"`
	Documents []Document     `json:"documents,omitempty"`
	Findings  []adr.Finding  `json:"findings,omitempty"`
	Entities  []adr.Shape    `json:"entities,omitempty"`
	Numbers   *NumberReport  `json:"numbers,omitempty"`
	Missing   []string       `json:"missing,omitempty"`
	Needs     *Needed        `json:"needs,omitempty"`
	Extra     map[string]any `json:"extra,omitempty"`
}

// NumberReport is what the numbers in use add up to.
type NumberReport struct {
	Next    int   `json:"next"`
	Highest int   `json:"highest"`
	Records int   `json:"records"`
	Gaps    []int `json:"gaps,omitempty"`
}

// Invoke runs one action. Nothing here reads or writes anything outside the
// arguments, so the same call against the same input always answers the same.
func (s *Server) Invoke(_ context.Context, request *duskv1alpha1.InvokeRequest) (*duskv1alpha1.InvokeResponse, error) {
	answer, err := s.run(request.GetAction(), request.GetParams().AsMap())
	if err != nil {
		if errors.Is(err, errNoSuchAction) {
			return nil, status.Errorf(codes.NotFound, "this plugin has no action named %q", request.GetAction())
		}
		return &duskv1alpha1.InvokeResponse{Done: true, Ok: false, Message: err.Error()}, nil
	}

	// An answer carrying what is still needed is a refusal, not a failure: the
	// caller is being asked for a field rather than told something broke.
	return &duskv1alpha1.InvokeResponse{
		Done: true, Ok: answer.Needs == nil, Message: answer.Says, Detail: detail(answer),
	}, nil
}

// DryRun runs the action and reports what it would hand back. Every action is
// read only, so previewing one and doing it are the same thing.
func (s *Server) DryRun(_ context.Context, request *duskv1alpha1.DryRunRequest) (*duskv1alpha1.DryRunResponse, error) {
	answer, err := s.run(request.GetAction(), request.GetParams().AsMap())
	if err != nil {
		return &duskv1alpha1.DryRunResponse{Supported: true, Summary: err.Error()}, nil
	}

	return &duskv1alpha1.DryRunResponse{
		Supported: true,
		Summary:   answer.Says + ". Nothing was changed, because nothing here can change anything",
		Detail:    detail(answer),
	}, nil
}

var errNoSuchAction = errors.New("no such action")

func (s *Server) run(action string, params map[string]any) (*Answer, error) {
	switch action {
	case ActionValidate:
		return validate(params)
	case ActionRender:
		return s.render(params)
	case ActionNext:
		return nextNumber(params)
	case ActionReindex:
		return reindex(params)
	case ActionSupersede:
		return s.supersede(params)
	case ActionAmend:
		return s.amend(params)
	case ActionRetire:
		return s.retire(params)
	case ActionEntities:
		return entities(params)
	}
	return nil, errNoSuchAction
}

func validate(params map[string]any) (*Answer, error) {
	if want := Missing(corpusProperties(), params, "records"); want != nil {
		return refuse("there is nothing to check", want), nil
	}

	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}

	findings := log.Check()
	about := plural(len(log.Records), "record")

	if only := number(params, "number"); only > 0 {
		record := log.Find(only)
		if record == nil {
			return nil, fmt.Errorf("no record is numbered %04d", only)
		}
		findings = log.CheckRecord(record)
		about = fmt.Sprintf("ADR-%04d", only)
	}

	says := fmt.Sprintf("%s, breaking none of the rules", about)
	if len(findings) > 0 {
		says = fmt.Sprintf("%s, breaking %s", about, plural(len(findings), "rule"))
	}
	return &Answer{Says: says, Findings: findings}, nil
}

func (s *Server) render(params map[string]any) (*Answer, error) {
	draft, want, err := s.draft(params)
	if err != nil {
		return nil, err
	}
	if want != nil {
		return refuse("this record cannot be written yet", want), nil
	}

	given, err := documents(params, "records")
	if err != nil {
		return nil, err
	}
	written := Document{
		Path:    directoryOf(params, given) + "/" + draft.FileName(),
		Content: draft.Render(),
	}
	return &Answer{
		Says:      fmt.Sprintf("ADR-%04d, %s. Write it to %s", draft.Number, draft.Title, written.Path),
		Documents: []Document{written},
		Extra:     map[string]any{"number": draft.Number, "summary": text(params, "summary")},
	}, nil
}

func nextNumber(params map[string]any) (*Answer, error) {
	numbers, err := numbersFrom(params)
	if err != nil {
		return nil, err
	}

	report := &NumberReport{Records: len(numbers)}
	for _, held := range numbers {
		if held > report.Highest {
			report.Highest = held
		}
	}
	report.Next = report.Highest + 1

	held := map[int]bool{}
	for _, number := range numbers {
		held[number] = true
	}
	for number := 1; number < report.Highest; number++ {
		if !held[number] {
			report.Gaps = append(report.Gaps, number)
		}
	}

	says := fmt.Sprintf("the next record is %04d", report.Next)
	if len(report.Gaps) > 0 {
		says += fmt.Sprintf(", and %s below it is unclaimed, which numbers never are",
			plural(len(report.Gaps), "number"))
	}
	return &Answer{Says: says, Numbers: report}, nil
}

func reindex(params map[string]any) (*Answer, error) {
	if want := Missing(corpusProperties(), params, "records"); want != nil {
		return refuse("there is nothing to index", want), nil
	}

	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}

	rows := log.Rows(summariesFrom(params))
	written := Document{Path: log.Index.Path, Content: log.Index.Render(rows)}

	says := fmt.Sprintf("an index listing all %d records. Write it to %s", len(rows), written.Path)
	if log.Index.Found && sameRows(rows, log.Index.Rows) {
		says = fmt.Sprintf("%s already lists all %d records, so this is what it already says",
			written.Path, len(rows))
	}
	return &Answer{Says: says, Documents: []Document{written}}, nil
}

func (s *Server) supersede(params map[string]any) (*Answer, error) {
	replaced, want, err := s.existing(params, ActionSupersede, "record")
	if err != nil {
		return nil, err
	}
	if want != nil {
		return refuse("this record cannot be superseded yet", want), nil
	}

	draft, want, err := s.draft(params)
	if err != nil {
		return nil, err
	}
	if want != nil {
		return refuse("the record replacing it cannot be written yet", want), nil
	}

	if draft.Number <= replaced.Number {
		draft.Number = replaced.Number + 1
	}
	draft.Supersedes = []adr.Reference{{Number: replaced.Number, File: replaced.FileName()}}

	successor := adr.Reference{Number: draft.Number, File: draft.FileName()}
	rewritten, err := adr.ReplaceStatus(replaced.Body,
		adr.SupersededStatus(successor, text(params, "scope"), text(params, "note")))
	if err != nil {
		return nil, err
	}

	written := directoryOf(params, []Document{{Path: replaced.Path}}) + "/" + draft.FileName()
	return &Answer{
		Says: fmt.Sprintf("ADR-%04d supersedes ADR-%04d, which keeps its file. Write both",
			draft.Number, replaced.Number),
		Documents: []Document{
			{Path: written, Content: draft.Render()},
			{Path: replaced.Path, Content: rewritten},
		},
		Extra: map[string]any{"number": draft.Number, "summary": text(params, "summary")},
	}, nil
}

func (s *Server) amend(params map[string]any) (*Answer, error) {
	record, want, err := s.existing(params, ActionAmend, "record", "summary", "body")
	if err != nil {
		return nil, err
	}
	if want != nil {
		return refuse("this record cannot be amended yet", want), nil
	}

	amended := adr.AppendAmendment(record.Body, s.today(), text(params, "summary"), text(params, "body"))
	amended, err = adr.ReplaceStatus(amended, adr.MarkAmended(record.StatusText))
	if err != nil {
		return nil, err
	}

	return &Answer{
		Says: fmt.Sprintf("ADR-%04d with a dated amendment and its status marked, the decision itself "+
			"untouched. Write it back", record.Number),
		Documents: []Document{{Path: record.Path, Content: amended}},
	}, nil
}

func (s *Server) retire(params map[string]any) (*Answer, error) {
	record, want, err := s.existing(params, ActionRetire, "record", "reason")
	if err != nil {
		return nil, err
	}
	if want != nil {
		return refuse("this record cannot be retired yet", want), nil
	}

	retired, err := adr.ReplaceStatus(record.Body, adr.RetiredStatus(s.today(), text(params, "reason")))
	if err != nil {
		return nil, err
	}

	return &Answer{
		Says: fmt.Sprintf("ADR-%04d retired, and kept, so what it rejected is still on the record. "+
			"Write it back", record.Number),
		Documents: []Document{{Path: record.Path, Content: retired}},
	}, nil
}

func entities(params map[string]any) (*Answer, error) {
	if want := Missing(merge(corpusProperties(), map[string]any{
		"namespace": stringField("What the refs are namespaced by, usually the repository name."),
	}), params, "records", "namespace"); want != nil {
		return refuse("there is nothing to declare", want), nil
	}

	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}

	shapes := log.Shapes(text(params, "namespace"), text(params, "base_url"))
	return &Answer{
		Says: fmt.Sprintf("%s to declare, the log and one per record. Relations are stated on the "+
			"entity that claims them", plural(len(shapes), "entity")),
		Entities: shapes,
	}, nil
}

// draft reads a record about to be written, reporting what is missing rather
// than filling it in. An invented rejected option is worse than no record.
func (s *Server) draft(params map[string]any) (adr.Draft, *Needed, error) {
	if want := Missing(renderProperties(), params,
		"title", "summary", "context", "options", "decision", "good", "bad", "rejected"); want != nil {
		return adr.Draft{}, want, nil
	}

	options := texts(params, "options")
	if len(options) < 2 {
		return adr.Draft{}, &Needed{
			Type: "object", Required: []string{"options"},
			Properties: map[string]any{"options": renderProperties()["options"]},
		}, nil
	}

	allocated, err := numberFor(params)
	if err != nil {
		return adr.Draft{}, nil, err
	}

	date := text(params, "date")
	if date == "" {
		date = s.today()
	}

	return adr.Draft{
		Number:   allocated,
		Title:    text(params, "title"),
		Date:     date,
		State:    stateFrom(text(params, "status")),
		Context:  text(params, "context"),
		Options:  options,
		Chosen:   number(params, "chosen"),
		Decision: text(params, "decision"),
		Good:     texts(params, "good"),
		Bad:      texts(params, "bad"),
		Rejected: texts(params, "rejected"),
	}, nil, nil
}

// numberFor takes the number given, and otherwise works it out from the records
// the caller passed. Numbers are never reused, so it follows the highest.
func numberFor(params map[string]any) (int, error) {
	if given := number(params, "number"); given > 0 {
		return given, nil
	}

	numbers, err := numbersFrom(params)
	if err != nil {
		return 0, err
	}

	highest := 0
	for _, held := range numbers {
		if held > highest {
			highest = held
		}
	}
	return highest + 1, nil
}

// existing reads the record an action acts on, which the caller passes in
// because this plugin cannot open a file.
func (s *Server) existing(params map[string]any, action string, required ...string) (*adr.Record, *Needed, error) {
	if want := Missing(propertiesOf(action), params, required...); want != nil {
		return nil, want, nil
	}

	held, ok := document(params, "record")
	if !ok {
		return nil, &Needed{
			Type: "object", Required: []string{"record"},
			Properties: map[string]any{"record": documentField("The record, its path and its current text.")},
		}, nil
	}

	record, err := adr.Parse(held.Path, []byte(held.Content))
	if err != nil {
		return nil, nil, err
	}
	return record, nil, nil
}

func propertiesOf(action string) map[string]any {
	for _, declared := range actions() {
		if declared.GetName() != action {
			continue
		}
		properties, _ := declared.GetParamsSchema().AsMap()["properties"].(map[string]any)
		return properties
	}
	return nil
}

// refuse asks for what is missing instead of guessing at it, in a shape a
// caller can put in front of a person without rewriting it.
func refuse(says string, want *Needed) *Answer {
	return &Answer{
		Says:    says + ": " + spoken(want.Required) + " " + isAre(len(want.Required)) + " needed, and not something to invent",
		Missing: want.Required,
		Needs:   want,
	}
}

func stateFrom(said string) adr.State {
	if strings.EqualFold(said, string(adr.Proposed)) {
		return adr.Proposed
	}
	return adr.Accepted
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

func spoken(names []string) string {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)

	switch len(sorted) {
	case 0:
		return "nothing"
	case 1:
		return sorted[0]
	case 2:
		return sorted[0] + " and " + sorted[1]
	default:
		return strings.Join(sorted[:len(sorted)-1], ", ") + " and " + sorted[len(sorted)-1]
	}
}

func isAre(count int) string {
	if count == 1 {
		return "is"
	}
	return "are"
}

func plural(count int, thing string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, thing)
	}
	return fmt.Sprintf("%d %ss", count, thing)
}
