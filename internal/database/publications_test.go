package database

import (
	"context"
	"path/filepath"
	"testing"

	"devnulll/internal/engine"
)

func TestPublicationUpsertStableSlug(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()

	slug, err := st.UpsertPublication(ctx, "slug1", Publication{BotID: "b1", AppRef: "a1", Name: "Shop", Design: `{"components":[]}`})
	if err != nil || slug != "slug1" {
		t.Fatalf("first publish: slug=%q err=%v", slug, err)
	}

	// Republish of the same (bot, app): row updated, slug unchanged.
	slug2, err := st.UpsertPublication(ctx, "slug2", Publication{BotID: "b1", AppRef: "a1", Name: "Shop v2", Design: `{"title":"x","components":[]}`})
	if err != nil || slug2 != "slug1" {
		t.Fatalf("republish: slug=%q err=%v (want stable slug1)", slug2, err)
	}
	p, err := st.PublicationBySlug(ctx, "slug1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Shop v2" || p.Design != `{"title":"x","components":[]}` || p.AppRef != "a1" {
		t.Fatalf("republish content mismatch: %+v", p)
	}
	if _, err := st.PublicationBySlug(ctx, "slug2"); err == nil {
		t.Fatal("slug2 must not exist (republish keeps the original slug)")
	}

	// A second app on the same bot gets its own row/slug.
	if _, err := st.UpsertPublication(ctx, "slug3", Publication{BotID: "b1", AppRef: "a2", Name: "Menu", Design: "{}"}); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListPublications(ctx, "b1")
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v %+v", err, list)
	}
	if list[0].Design != "" {
		t.Fatalf("list must not carry the design payload: %+v", list[0])
	}

	if err := st.DeletePublication(ctx, "b1", "a1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublicationBySlug(ctx, "slug1"); err == nil {
		t.Fatal("expected error after delete")
	}
	if list, _ = st.ListPublications(ctx, "b1"); len(list) != 1 || list[0].AppRef != "a2" {
		t.Fatalf("after delete: %+v", list)
	}
}

func TestDeleteCascadesPublications(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()

	mkBot := func(id, proj string) {
		b := &engine.Bot{ID: id, Title: "B", StartNode: "n", Nodes: map[string]engine.Node{"n": {ID: "n", Type: engine.NodeSendMessage}}}
		if err := st.InsertBot(ctx, proj, b); err != nil {
			t.Fatal(err)
		}
	}
	mkBot("b1", "p1")
	mkBot("b2", "p2")
	if _, err := st.UpsertPublication(ctx, "s1", Publication{BotID: "b1", AppRef: "a1", Name: "A", Design: "{}"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPublication(ctx, "s2", Publication{BotID: "b2", AppRef: "a2", Name: "B", Design: "{}"}); err != nil {
		t.Fatal(err)
	}

	if err := st.DeleteBot(ctx, "b1"); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.ListPublications(ctx, "b1"); len(list) != 0 {
		t.Fatalf("bot cascade failed: %+v", list)
	}

	if err := st.DeleteProject(ctx, "p2"); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.ListPublications(ctx, "b2"); len(list) != 0 {
		t.Fatalf("project cascade failed: %+v", list)
	}
}

// client_ref: set, listed, and survives a reopen (migration is idempotent).
func TestClientRefRoundTripAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	b := &engine.Bot{ID: "b1", Title: "B", StartNode: "n", Nodes: map[string]engine.Node{"n": {ID: "n", Type: engine.NodeSendMessage}}}
	if err := st.InsertBot(ctx, "p1", b); err != nil {
		t.Fatal(err)
	}
	bots, err := st.ListBots(ctx, "p1")
	if err != nil || len(bots) != 1 || bots[0].ClientRef != "" {
		t.Fatalf("fresh bot: %v %+v", err, bots)
	}
	if err := st.SetBotClientRef(ctx, "b1", "local42"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	st2, err := Open(path) // second Open re-runs schema + ALTERs
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()
	bots, err = st2.ListBots(ctx, "p1")
	if err != nil || len(bots) != 1 || bots[0].ClientRef != "local42" {
		t.Fatalf("after reopen: %v %+v", err, bots)
	}
}
