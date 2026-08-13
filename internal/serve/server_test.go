package serve

import (
	"strings"
	"testing"

	"github.com/NerdsWhoFish/dusk-plugin-sdk/conformance"
	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
)

func described(t *testing.T) *duskv1alpha1.DescribeResponse {
	t.Helper()

	described, err := testServer().Describe(t.Context(), &duskv1alpha1.DescribeRequest{})
	if err != nil {
		t.Fatalf("describing: %v", err)
	}
	return described
}

func TestDescribeIsContractClean(t *testing.T) {
	if result := conformance.ValidateDescribe(described(t)); !result.OK() {
		t.Fatalf("what this plugin says about itself is wrong:\n%s", result.Error())
	}
}

// TestADR0006_EveryActionIsReadOnly holds the rule that this plugin can do no
// harm. Nothing it offers reaches a system, so nothing needs a proof token,
// nothing asks for confirmation, and there is no chain to approve.
func TestADR0006_EveryActionIsReadOnly(t *testing.T) {
	for _, action := range described(t).GetActions() {
		if action.GetClass() != duskv1alpha1.ActionClass_ACTION_CLASS_READ_ONLY {
			t.Errorf("%s is %s, and nothing here touches anything", action.GetName(), action.GetClass())
		}
		if action.GetProofFrom() != "" {
			t.Errorf("%s asks for a proof token, which only a write needs", action.GetName())
		}
		if len(action.GetThen()) != 0 {
			t.Errorf("%s declares a chain, and a plugin scoped step cannot be resolved", action.GetName())
		}
		if len(action.GetAppliesToKinds()) != 0 {
			t.Errorf("%s applies to %v, and this plugin works on repositories Dusk has never seen",
				action.GetName(), action.GetAppliesToKinds())
		}
	}
}

// TestADR0004_NoKindsAreEmitted holds the rule that declared records are not
// reported as drift. Coverage is derived from what plugins observe, so a kind
// this one claims to emit and never does would read as an entity gone missing.
func TestADR0004_NoKindsAreEmitted(t *testing.T) {
	if kinds := described(t).GetEmitsKinds(); len(kinds) != 0 {
		t.Errorf("it claims to emit %v, and it observes nothing", kinds)
	}
	if fields := described(t).GetConfigFields(); len(fields) != 0 {
		t.Errorf("it declares %d config fields, and it reaches nothing to configure", len(fields))
	}
	if described(t).GetBudget() != nil {
		t.Error("it declares a budget, and it draws on no upstream quota")
	}
}

func TestIngestReturnsAnEmptyBatchRatherThanFailing(t *testing.T) {
	stream := &collecting{}
	if err := testServer().Ingest(&duskv1alpha1.IngestRequest{}, stream); err != nil {
		t.Fatalf("ingesting: %v", err)
	}

	if len(stream.sent) != 1 {
		t.Fatalf("sent %d batches, want one", len(stream.sent))
	}
	batch := stream.sent[0].GetBatch()
	if batch.GetSchemaVersion() != conformance.SchemaVersion {
		t.Errorf("the batch is version %q", batch.GetSchemaVersion())
	}
	if len(batch.GetEntities()) != 0 || batch.GetPartial() {
		t.Error("an empty batch is the whole point, and partial would mean it tried to look")
	}
}

// TestADR0003_RecordsCarryWhatANoteCannot holds the argument for these being
// entities rather than notes of kind decision: a number, a state, and an edge
// to what they replaced, none of which a note has anywhere to put.
func TestADR0003_RecordsCarryWhatANoteCannot(t *testing.T) {
	held := newFixture(t)
	held.write(t, "adr/0003-a-successor.md",
		record(3, "A successor", "Accepted. Supersedes [ADR-0001](0001-store-in-sqlite.md)."))

	answer, response := invoke(t, ActionEntities, with(held.corpus(t), map[string]any{
		"namespace": "example",
		"base_url":  "https://example.com/owner/repo/blob/main",
	}))
	if !response.GetOk() {
		t.Fatalf("entities refused: %s", response.GetMessage())
	}
	if !strings.Contains(response.GetMessage(), "4 entities to declare") {
		t.Errorf("it says %q, and there are four of them", response.GetMessage())
	}

	successor := shapeOf(t, answer.Entities, "adr:example/0003")
	if successor.Kind != adr.KindRecord {
		t.Errorf("its kind is %q", successor.Kind)
	}
	if successor.Attributes["number"] != "0003" || successor.Attributes["state"] != "Accepted" {
		t.Errorf("it carries %v", successor.Attributes)
	}
	if successor.Attributes["url"] != "https://example.com/owner/repo/blob/main/adr/0003-a-successor.md" {
		t.Errorf("its url is %q, and url is what the page links to", successor.Attributes["url"])
	}
	if len(successor.Relations) != 1 || successor.Relations[0].To != "adr:example/0001" {
		t.Errorf("it relates to %v, want a supersedes edge to 0001", successor.Relations)
	}

	log := shapeOf(t, answer.Entities, "adr_log:example/adr")
	if log.Kind != adr.KindLog || len(log.Relations) != 3 {
		t.Errorf("the log holds %d records", len(log.Relations))
	}
}

// TestADR0008_RelationsAreStatedOnce holds the rule that an edge is emitted in
// the direction its file states, because Dusk answers neighbours from either
// end and a mirrored edge is a second source of truth.
func TestADR0008_RelationsAreStatedOnce(t *testing.T) {
	held := newFixture(t)
	held.write(t, "adr/0003-a-successor.md",
		record(3, "A successor", "Accepted. Supersedes [ADR-0001](0001-store-in-sqlite.md)."))
	held.write(t, "adr/0001-store-in-sqlite.md",
		record(1, "Store the index in SQLite", "Accepted, and superseded by [ADR-0003](0003-a-successor.md)."))

	answer, _ := invoke(t, ActionEntities, with(held.corpus(t), map[string]any{"namespace": "example"}))

	edges := 0
	for _, shape := range answer.Entities {
		for _, edge := range shape.Relations {
			if edge.Type == adr.RelationSupersedes {
				edges++
			}
		}
	}
	if edges != 1 {
		t.Errorf("both sides state the supersede and %d edges came out, want one", edges)
	}

	replaced := shapeOf(t, answer.Entities, "adr:example/0001")
	if replaced.Attributes["superseded_by"] != "0003" {
		t.Errorf("the replaced record reads %q, and a reader needs to see it is replaced",
			replaced.Attributes["superseded_by"])
	}
}

// A supersede only the replaced record states still has to reach the graph, on
// the successor, because only outbound relations are declarable. The corpus
// this was built against has exactly one of these.
func TestASupersedeOnlyOneSideStatesStillBecomesAnEdge(t *testing.T) {
	held := newFixture(t)
	held.write(t, "adr/0003-a-successor.md", record(3, "A successor", "Accepted"))
	held.write(t, "adr/0001-store-in-sqlite.md",
		record(1, "Store the index in SQLite", "Accepted, and superseded by [ADR-0003](0003-a-successor.md)."))

	answer, _ := invoke(t, ActionEntities, with(held.corpus(t), map[string]any{"namespace": "example"}))

	successor := shapeOf(t, answer.Entities, "adr:example/0003")
	if len(successor.Relations) != 1 || successor.Relations[0].To != "adr:example/0001" {
		t.Errorf("the successor states %v, and it is the only end that can state it", successor.Relations)
	}
	if len(shapeOf(t, answer.Entities, "adr:example/0001").Relations) != 0 {
		t.Error("the replaced record states an edge it cannot declare")
	}
}

func shapeOf(t *testing.T, shapes []adr.Shape, ref string) adr.Shape {
	t.Helper()

	for _, shape := range shapes {
		if shape.Ref == ref {
			return shape
		}
	}
	t.Fatalf("nothing was shaped for %s", ref)
	return adr.Shape{}
}

// collecting stands in for the host's stream.
type collecting struct {
	duskv1alpha1.PluginService_IngestServer
	sent []*duskv1alpha1.IngestResponse
}

func (c *collecting) Send(response *duskv1alpha1.IngestResponse) error {
	c.sent = append(c.sent, response)
	return nil
}
