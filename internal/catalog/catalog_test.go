package catalog

import (
	"encoding/json"
	"testing"

	"devnulll/internal/engine"
)

// serverOnlyTypes are engine node types intentionally kept out of the
// open-source palette: they require the hosted control-plane / Public API, which
// is not part of this build. The engine still carries them (additively) so
// configs round-trip, but they never appear as a draggable block here.
var serverOnlyTypes = map[engine.NodeType]bool{
	engine.NodeTriggerWebhook: true,
}

// Every engine node type must be described in the catalog — except the
// server-only types above — and the catalog must not invent types the engine
// can't decode. This is the guard against adding a block and forgetting to wire
// it into the UI contract.
func TestCatalogMatchesEngineRegistry(t *testing.T) {
	want := 0
	for _, nt := range engine.AllNodeTypes {
		// The engine must be able to decode every type (catches a missing DecodeData case).
		if _, err := (engine.Node{Type: nt}).DecodeData(); err != nil {
			t.Errorf("engine cannot decode %q: %v", nt, err)
		}
		if serverOnlyTypes[nt] {
			if _, ok := ByType(nt); ok {
				t.Errorf("server-only type %q must not be in the OSS catalog", nt)
			}
			continue
		}
		want++
		if _, ok := ByType(nt); !ok {
			t.Errorf("node type %q has no catalog entry", nt)
		}
	}
	if len(All()) != want {
		t.Errorf("catalog has %d blocks, expected %d engine types (minus server-only)", len(All()), want)
	}
}

func TestCatalogWellFormed(t *testing.T) {
	seen := map[engine.NodeType]bool{}
	for _, b := range All() {
		if seen[b.Type] {
			t.Errorf("duplicate catalog entry for %q", b.Type)
		}
		seen[b.Type] = true

		if b.Label == "" || b.Category == "" {
			t.Errorf("%q: missing label or category", b.Type)
		}
		if !b.DynamicOutcomes && len(b.Outcomes) == 0 && b.Type != engine.NodeGoto {
			t.Errorf("%q: no outcomes and not dynamic/goto", b.Type)
		}
		for _, f := range b.Fields {
			if f.Name == "" || f.Label == "" {
				t.Errorf("%q: field with empty name/label", b.Type)
			}
			if f.Type == FieldSelect && len(f.Options) == 0 {
				t.Errorf("%q field %q: select without options", b.Type, f.Name)
			}
		}
	}
}

func TestCatalogTiers(t *testing.T) {
	// The open-source build ships Free blocks only — no Paid block should leak
	// into the palette catalog.
	for _, b := range All() {
		if b.Tier != TierFree {
			t.Fatalf("catalog should be Free-only, got %s tier on %s", b.Tier, b.Type)
		}
	}
	cmd, _ := ByType(engine.NodeTriggerCommand)
	if cmd.Tier != TierFree || !cmd.IsTrigger {
		t.Fatalf("trigger_command should be Free trigger: %+v", cmd)
	}
}

func TestCatalogJSONSerializable(t *testing.T) {
	data, err := json.Marshal(All())
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 1000 {
		t.Fatalf("catalog JSON suspiciously small: %d bytes", len(data))
	}
	// Round-trips into a generic shape the frontend would consume.
	var generic []map[string]any
	if err := json.Unmarshal(data, &generic); err != nil {
		t.Fatal(err)
	}
	if len(generic) != len(All()) {
		t.Fatalf("round-trip lost blocks: %d vs %d", len(generic), len(All()))
	}
}
