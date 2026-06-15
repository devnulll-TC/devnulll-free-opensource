package database

import (
	"context"
	"path/filepath"
	"testing"

	"devnulll/internal/engine"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestStateRoundTrip(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()

	if _, ok, err := st.Get(ctx, "bot1", 42); err != nil || ok {
		t.Fatalf("expected not found, ok=%v err=%v", ok, err)
	}

	want := engine.UserState{CurrentNodeID: "n_ask", Vars: map[string]string{"age": "25", "name": "Егор"}}
	if err := st.Set(ctx, "bot1", 42, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.Get(ctx, "bot1", 42)
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if got.CurrentNodeID != "n_ask" || got.Vars["age"] != "25" || got.Vars["name"] != "Егор" {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}

	// upsert: overwrite same key
	want2 := engine.UserState{CurrentNodeID: "", Vars: map[string]string{"age": "30"}}
	if err := st.Set(ctx, "bot1", 42, want2); err != nil {
		t.Fatal(err)
	}
	got, _, _ = st.Get(ctx, "bot1", 42)
	if got.CurrentNodeID != "" || got.Vars["age"] != "30" {
		t.Fatalf("update mismatch: %+v", got)
	}
}

func TestBotRoundTrip(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()

	bot := &engine.Bot{
		ID: "bot1", Title: "Shop", Username: "shop_bot", TokenRef: "keyring://bot1", StartNode: "n_start",
		Nodes: map[string]engine.Node{
			"n_start": {ID: "n_start", Type: engine.NodeTriggerCommand, Next: map[string]string{engine.OutDefault: "n_msg"}},
			"n_msg":   {ID: "n_msg", Type: engine.NodeSendMessage},
		},
	}
	if err := st.SaveBot(ctx, bot); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadBot(ctx, "bot1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Shop" || got.StartNode != "n_start" || len(got.Nodes) != 2 {
		t.Fatalf("bot roundtrip mismatch: %+v", got)
	}
	if _, err := st.LoadBot(ctx, "nope"); err == nil {
		t.Fatal("expected error loading missing bot")
	}
}

// The store can be used wherever the engine needs a StateStore.
func TestStoreUsableByRunner(t *testing.T) {
	st := openTemp(t)
	var _ engine.StateStore = st
}

func TestMiniAppCRUD(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()

	if err := st.CreateMiniApp(ctx, MiniApp{ID: "m1", BotID: "bot1", Name: "Форма", Design: `{"components":[]}`}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMiniApp(ctx, MiniApp{ID: "m2", BotID: "bot1", Name: "Меню", Design: `{"components":[{"type":"heading"}]}`}); err != nil {
		t.Fatal(err)
	}
	// другой бот — в листинг bot1 не попадает
	if err := st.CreateMiniApp(ctx, MiniApp{ID: "m3", BotID: "bot2", Name: "Другой", Design: `{}`}); err != nil {
		t.Fatal(err)
	}

	metas, err := st.ListMiniApps(ctx, "bot1")
	if err != nil {
		t.Fatal(err)
	}
	if len(metas) != 2 || metas[0].Name != "Форма" || metas[1].Name != "Меню" {
		t.Fatalf("list mismatch: %+v", metas)
	}

	got, err := st.LoadMiniApp(ctx, "m2")
	if err != nil {
		t.Fatal(err)
	}
	if got.BotID != "bot1" || got.Design != `{"components":[{"type":"heading"}]}` {
		t.Fatalf("load mismatch: %+v", got)
	}

	if err := st.SaveMiniApp(ctx, "m2", "Меню v2", `{"components":[{"type":"text"}]}`); err != nil {
		t.Fatal(err)
	}
	got, _ = st.LoadMiniApp(ctx, "m2")
	if got.Name != "Меню v2" || got.Design != `{"components":[{"type":"text"}]}` {
		t.Fatalf("save mismatch: %+v", got)
	}

	if err := st.DeleteMiniApp(ctx, "m1"); err != nil {
		t.Fatal(err)
	}
	metas, _ = st.ListMiniApps(ctx, "bot1")
	if len(metas) != 1 || metas[0].ID != "m2" {
		t.Fatalf("after delete: %+v", metas)
	}
	if _, err := st.LoadMiniApp(ctx, "m1"); err == nil {
		t.Fatal("expected error loading deleted mini app")
	}
}

// Deleting a bot cascades to its mini apps.
func TestDeleteBotCascadesMiniApps(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()

	bot := &engine.Bot{ID: "bot1", Title: "B", StartNode: "n", Nodes: map[string]engine.Node{"n": {ID: "n", Type: engine.NodeSendMessage}}}
	if err := st.InsertBot(ctx, "proj1", bot); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMiniApp(ctx, MiniApp{ID: "m1", BotID: "bot1", Name: "A", Design: "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteBot(ctx, "bot1"); err != nil {
		t.Fatal(err)
	}
	metas, _ := st.ListMiniApps(ctx, "bot1")
	if len(metas) != 0 {
		t.Fatalf("expected cascade delete, got %+v", metas)
	}
}
