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

	// Question ends the turn rather than being reported, so it is lifted onto
	// the response instead of travelling in the detail.
	Question *duskv1alpha1.Elicit `json:"-"`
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
	answer, err := s.run(request.GetAction(), request.GetParams().AsMap(), request.GetElicited())
	if err != nil {
		if errors.Is(err, errNoSuchAction) {
			return nil, status.Errorf(codes.NotFound, "this plugin has no action named %q", request.GetAction())
		}
		return &duskv1alpha1.InvokeResponse{Done: true, Ok: false, Message: err.Error()}, nil
	}

	if answer.Question != nil {
		return &duskv1alpha1.InvokeResponse{Elicit: answer.Question}, nil
	}

	// An answer carrying what is still needed is a refusal, not a failure: the
	// caller is being asked for a field rather than told something broke.
	return &duskv1alpha1.InvokeResponse{
		Done: true, Ok: answer.Needs == nil, Message: answer.Says, Detail: detail(answer),
	}, nil
}

// DryRun reports what would happen without asking anybody anything, so a
// preview of an asking action shows what it would want (ADR-0046).
func (s *Server) DryRun(_ context.Context, request *duskv1alpha1.DryRunRequest) (*duskv1alpha1.DryRunResponse, error) {
	answer, err := s.run(request.GetAction(), request.GetParams().AsMap(), nil)
	if err != nil {
		return &duskv1alpha1.DryRunResponse{Supported: true, Summary: err.Error()}, nil
	}

	if answer.Question != nil {
		return &duskv1alpha1.DryRunResponse{
			Supported: true,
			Summary:   "it would ask for " + spoken(fieldsOf(answer.Question)) + " before writing anything",
			Detail:    answer.Question.GetSchema(),
		}, nil
	}

	return &duskv1alpha1.DryRunResponse{
		Supported: true,
		Summary:   answer.Says + ". Nothing was changed, because nothing here can change anything",
		Detail:    detail(answer),
	}, nil
}

var errNoSuchAction = errors.New("no such action")

func (s *Server) run(action string, params map[string]any, given *duskv1alpha1.Elicited) (*Answer, error) {
	params, state, err := answered(action, params, given)
	if err != nil {
		return nil, err
	}
	if state != nil && state.Action != action {
		return nil, fmt.Errorf("that answer was to a question %s asked, not %s", state.Action, action)
	}

	switch action {
	case ActionValidate:
		return validate(params)
	case ActionRender:
		return s.render(params, state)
	case ActionNext:
		return nextNumber(params)
	case ActionReindex:
		return reindex(params)
	case ActionSupersede:
		return s.supersede(params, state)
	case ActionAmend:
		return s.amend(params, state)
	case ActionRetire:
		return s.retire(params, state)
	case ActionEntities:
		return entities(params)
	}
	return nil, errNoSuchAction
}

func validate(params map[string]any) (*Answer, error) {
	if want := needCorpus(params, "records"); want != nil {
		return refuse("there is nothing to check", want), nil
	}

	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}
	if err := loaded(log); err != nil {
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

func (s *Server) render(params map[string]any, state *resume) (*Answer, error) {
	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}

	draft, want, err := s.draft(params, log)
	if err != nil {
		return nil, err
	}
	if want != nil {
		return s.askFor(ActionRender, "this record cannot be written yet",
			fmt.Sprintf("Recording a decision in %s, as ADR-%04d.", log.Directory, log.Next()), want, state)
	}

	written := Document{
		Path:    log.Directory + "/" + draft.FileName(),
		Content: draft.Render(),
	}

	documents, indexed, err := withIndex(params, log, []Document{written},
		map[int]string{draft.Number: text(params, "summary")})
	if err != nil {
		return nil, err
	}

	return &Answer{
		Says:      fmt.Sprintf("ADR-%04d, %s. Write %s%s", draft.Number, draft.Title, written.Path, indexed),
		Documents: documents,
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
	if want := needCorpus(params, "paths"); want != nil {
		return refuse("there is nothing to index", want), nil
	}

	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}

	written, err := indexOf(log, summariesFrom(params))
	if err != nil {
		return nil, err
	}

	rows := len(log.Records)
	says := fmt.Sprintf("an index listing all %d records. Write it to %s", rows, written.Path)
	if log.Index.Found && sameRows(log.Rows(summariesFrom(params)), log.Index.Rows) {
		says = fmt.Sprintf("%s already lists all %d records, so this is what it already says", written.Path, rows)
	}
	return &Answer{Says: says, Documents: []Document{written}}, nil
}

func (s *Server) supersede(params map[string]any, state *resume) (*Answer, error) {
	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}

	replaced, want, err := s.existing(params, ActionSupersede, "record")
	if err != nil {
		return nil, err
	}
	if want != nil {
		return s.askFor(ActionSupersede, "this record cannot be superseded yet",
			"Replacing a decision. Which one is already known.", want, state)
	}

	draft, want, err := s.draft(params, log)
	if err != nil {
		return nil, err
	}
	if want != nil {
		return s.askFor(ActionSupersede, "the record replacing it cannot be written yet",
			fmt.Sprintf("Replacing ADR-%04d, %s, with a new decision.", replaced.Number, replaced.Title), want, state)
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

	written := []Document{
		{Path: log.Directory + "/" + draft.FileName(), Content: draft.Render()},
		{Path: replaced.Path, Content: rewritten},
	}

	documents, indexed, err := withIndex(params, log, written, map[int]string{draft.Number: text(params, "summary")})
	if err != nil {
		return nil, err
	}

	return &Answer{
		Says: fmt.Sprintf("ADR-%04d supersedes ADR-%04d, which keeps its file. Write both%s",
			draft.Number, replaced.Number, indexed),
		Documents: documents,
		Extra:     map[string]any{"number": draft.Number, "summary": text(params, "summary")},
	}, nil
}

func (s *Server) amend(params map[string]any, state *resume) (*Answer, error) {
	record, want, err := s.existing(params, ActionAmend, "record", "summary", "body")
	if err != nil {
		return nil, err
	}
	if want != nil {
		return s.askFor(ActionAmend, "this record cannot be amended yet",
			correcting("Correcting", record, params), want, state)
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

func (s *Server) retire(params map[string]any, state *resume) (*Answer, error) {
	record, want, err := s.existing(params, ActionRetire, "record", "reason")
	if err != nil {
		return nil, err
	}
	if want != nil {
		return s.askFor(ActionRetire, "this record cannot be retired yet",
			correcting("Retiring", record, params), want, state)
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
	if want := Missing(propertiesOf(ActionEntities), params, "namespace"); want != nil {
		return refuse("nothing can be declared without a namespace", want), nil
	}
	if want := needCorpus(params, "records"); want != nil {
		return refuse("there is nothing to declare", want), nil
	}

	log, err := logFrom(params)
	if err != nil {
		return nil, err
	}
	if err := loaded(log); err != nil {
		return nil, err
	}

	shapes := log.Shapes(text(params, "namespace"), text(params, "base_url"))
	return &Answer{
		Says: fmt.Sprintf("%s to declare, the log and one per record. Relations are stated on the "+
			"entity that claims them", plural(len(shapes), "entity")),
		Entities: shapes,
	}, nil
}

// withIndex adds the rebuilt index when the caller passed one, so the record
// and the row that lists it are written in the same commit (ADR-0010).
func withIndex(params map[string]any, log *adr.Log, written []Document, summaries map[int]string) ([]Document, string, error) {
	if _, ok := document(params, "index"); !ok {
		return written, ". Pass the index too and this call rebuilds that as well", nil
	}

	held := append([]*adr.Record(nil), log.Records...)
	for _, document := range written {
		if !adr.IsRecord(document.Path) {
			continue
		}
		record, err := adr.Parse(document.Path, []byte(document.Content))
		if err != nil {
			return nil, "", err
		}
		held = append(held, record)
	}

	index, err := indexOf(adr.NewLog(log.Directory, held, log.Index), summaries)
	if err != nil {
		return nil, "", err
	}
	return append(written, index), " and " + index.Path + ", together", nil
}

// indexOf renders the index, refusing to invent a row for a record nothing can
// name. A guessed title lands in a file and stays there.
func indexOf(log *adr.Log, summaries map[int]string) (Document, error) {
	if untitled := log.Untitled(); len(untitled) > 0 {
		return Document{}, fmt.Errorf(
			"%s is in the directory, the index does not list it, and its text was not passed in, "+
				"so there is nothing to call it", listRecords(untitled))
	}
	return Document{Path: log.Index.Path, Content: log.Index.Render(log.Rows(summaries))}, nil
}

// needCorpus asks for the directory when neither shape of it arrived. Which
// shape it asks for is what that action actually needs to do its job.
func needCorpus(params map[string]any, shape string) *Needed {
	records, _ := params["records"].([]any)
	if len(listOf(params["paths"])) > 0 || len(records) > 0 {
		return nil
	}
	return Missing(corpusProperties(), params, shape)
}

// loaded refuses to judge a record nobody read. A path with no text is enough
// to allocate a number and not enough to say whether a decision is sound.
func loaded(log *adr.Log) error {
	if unloaded := log.Unloaded(); len(unloaded) > 0 {
		return fmt.Errorf("%s came in as a file name with no text, and this needs to read them",
			listRecords(unloaded))
	}
	return nil
}

func listRecords(records []*adr.Record) string {
	named := make([]string, 0, len(records))
	for _, record := range records {
		named = append(named, fmt.Sprintf("%04d", record.Number))
	}
	return spoken(named)
}

func correcting(verb string, record *adr.Record, params map[string]any) string {
	if record != nil {
		return fmt.Sprintf("%s ADR-%04d, %s.", verb, record.Number, record.Title)
	}
	if held, ok := document(params, "record"); ok {
		return fmt.Sprintf("%s %s.", verb, held.Path)
	}
	return verb + " a decision."
}

// askFor puts one question, or says why it will not put another. Nothing is
// defaulted: an invented rejected option is the failure this exists to stop.
func (s *Server) askFor(action, says, subject string, want *Needed, state *resume) (*Answer, error) {
	turn, outcome := 0, ""
	if state != nil {
		turn, outcome = state.Turn, state.Outcome
	}

	wanted := spoken(want.Required) + " " + isAre(len(want.Required))
	switch outcome {
	case Declined:
		return refuse(says, want, wanted+" declined, so nothing was written"), nil
	case Cancelled:
		return refuse(says, want, "the question was closed, so nothing was written"), nil
	case Unsupported:
		return refuse(says, want, "nobody was attached to answer, so "+wanted+
			" needed in the call itself"), nil
	}

	if turn >= MaxAsks {
		return refuse(says, want, wanted+" still empty after being asked "+
			plural(MaxAsks, "time")+", so nothing was written"), nil
	}

	question := ask(action, subject+"\n\n"+guidance, want, turn+1)
	if question == nil {
		return refuse(says, want), nil
	}
	return &Answer{Says: says, Missing: want.Required, Needs: want, Question: question}, nil
}

// guidance is what the person reads under the prompt. The last sentence is the
// point of the whole mechanism.
const guidance = "Answer in your own words, and put one item per line where a list is asked for. " +
	"If you do not know why an option was rejected, say so rather than giving a reason nobody gave."

// draft reads a record about to be written, reporting what is missing rather
// than filling it in.
func (s *Server) draft(params map[string]any, log *adr.Log) (adr.Draft, *Needed, error) {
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

	allocated := number(params, "number")
	if allocated <= 0 {
		allocated = log.Next()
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

// existing reads the record an action acts on. It parses before reporting what
// else is missing, so a question can still name the decision it is about.
func (s *Server) existing(params map[string]any, action string, required ...string) (*adr.Record, *Needed, error) {
	var record *adr.Record

	if held, ok := document(params, "record"); ok {
		parsed, err := adr.Parse(held.Path, []byte(held.Content))
		if err != nil {
			return nil, nil, err
		}
		if !parsed.Loaded() {
			return nil, nil, fmt.Errorf("%s came in with no text, and rewriting it needs what it says", held.Path)
		}
		record = parsed
	}

	return record, Missing(propertiesOf(action), params, required...), nil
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

func fieldsOf(question *duskv1alpha1.Elicit) []string {
	held, _ := question.GetSchema().AsMap()["required"].([]any)

	named := make([]string, 0, len(held))
	for _, value := range held {
		if name, ok := value.(string); ok {
			named = append(named, name)
		}
	}
	return named
}

// refuse asks for what is missing instead of guessing at it, in a shape a
// caller can put in front of a person without rewriting it.
func refuse(says string, want *Needed, because ...string) *Answer {
	said := spoken(want.Required) + " " + isAre(len(want.Required)) + " needed, and not something to invent"
	if len(because) > 0 {
		said = because[0]
	}
	return &Answer{Says: says + ": " + said, Missing: want.Required, Needs: want}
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
