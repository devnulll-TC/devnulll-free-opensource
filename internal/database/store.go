// Package database is the local SQLite persistence layer (modernc.org/sqlite,
// CGO-free). It implements engine.StateStore and stores bot configs.
package database

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"

	"devnulll/internal/engine"
)

//go:embed schema.sql
var schemaSQL string

// Store is the local SQLite store. Safe for concurrent use via the sql pool.
type Store struct {
	db *sql.DB
}

// Store satisfies the engine persistence boundary.
var _ engine.StateStore = (*Store)(nil)

// Open opens (creating if needed) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	for _, stmt := range strings.Split(schemaSQL, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("migrate: %w", err)
		}
	}
	// Migrate pre-projects databases: add the column if it isn't there yet.
	// CREATE TABLE IF NOT EXISTS won't alter an existing table, so do it here and
	// ignore the "duplicate column name" error on already-migrated stores.
	if _, err := db.Exec(`ALTER TABLE telegram_bots ADD COLUMN project_id TEXT`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		db.Close()
		return nil, fmt.Errorf("migrate project_id: %w", err)
	}
	// client_ref ties a server-side bot back to the desktop bot it was deployed
	// from, so the hosted edition's redeploy updates the same server bot instead of
	// importing a copy. Unused by this local build; kept so configs round-trip.
	if _, err := db.Exec(`ALTER TABLE telegram_bots ADD COLUMN client_ref TEXT`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		db.Close()
		return nil, fmt.Errorf("migrate client_ref: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// --- engine.StateStore ---

func (s *Store) Get(ctx context.Context, botID string, userID int64) (engine.UserState, bool, error) {
	var nodeID string
	var ctxData sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT current_node_id, context_data FROM bot_user_states WHERE bot_id=? AND user_id=?`,
		botID, userID).Scan(&nodeID, &ctxData)
	if err == sql.ErrNoRows {
		return engine.UserState{}, false, nil
	}
	if err != nil {
		return engine.UserState{}, false, err
	}
	st := engine.UserState{CurrentNodeID: nodeID, Vars: map[string]string{}}
	if ctxData.Valid && ctxData.String != "" {
		if err := json.Unmarshal([]byte(ctxData.String), &st.Vars); err != nil {
			return engine.UserState{}, false, fmt.Errorf("decode context_data: %w", err)
		}
	}
	return st, true, nil
}

func (s *Store) Set(ctx context.Context, botID string, userID int64, st engine.UserState) error {
	vars, err := json.Marshal(st.Vars)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO bot_user_states (bot_id, user_id, current_node_id, context_data, updated_at)
		 VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(bot_id, user_id) DO UPDATE SET
		   current_node_id = excluded.current_node_id,
		   context_data    = excluded.context_data,
		   updated_at      = CURRENT_TIMESTAMP`,
		botID, userID, st.CurrentNodeID, string(vars))
	return err
}

// --- bot config persistence ---

// SaveBot upserts a bot config (the full engine.Bot graph as JSON).
func (s *Store) SaveBot(ctx context.Context, b *engine.Bot) error {
	graph, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO telegram_bots (id, token_ref, title, username, graph_schema)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   token_ref    = excluded.token_ref,
		   title        = excluded.title,
		   username     = excluded.username,
		   graph_schema = excluded.graph_schema`,
		b.ID, b.TokenRef, b.Title, b.Username, string(graph))
	return err
}

// LoadBot loads a bot config by id.
func (s *Store) LoadBot(ctx context.Context, id string) (*engine.Bot, error) {
	var graph string
	err := s.db.QueryRowContext(ctx, `SELECT graph_schema FROM telegram_bots WHERE id=?`, id).Scan(&graph)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("bot %q not found", id)
	}
	if err != nil {
		return nil, err
	}
	var b engine.Bot
	if err := json.Unmarshal([]byte(graph), &b); err != nil {
		return nil, fmt.Errorf("decode graph: %w", err)
	}
	return &b, nil
}

// --- projects ---

// Project is a project row.
type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// BotMeta is a lightweight bot listing row (no graph).
type BotMeta struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	Status    string `json:"status"`
	ClientRef string `json:"client_ref"`
}

func (s *Store) CreateProject(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO projects (id, name) VALUES (?, ?)`, id, name)
	return err
}

func (s *Store) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, created_at FROM projects ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) RenameProject(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET name=? WHERE id=?`, name, id)
	return err
}

// DeleteProject removes a project and cascades to its bots and their user state,
// all in one transaction.
func (s *Store) DeleteProject(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM bot_user_states WHERE bot_id IN (SELECT id FROM telegram_bots WHERE project_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM bot_events WHERE bot_id IN (SELECT id FROM telegram_bots WHERE project_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM mini_apps WHERE bot_id IN (SELECT id FROM telegram_bots WHERE project_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM mini_app_publications WHERE bot_id IN (SELECT id FROM telegram_bots WHERE project_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM telegram_bots WHERE project_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CountProjects(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&n)
	return n, err
}

// --- mini apps (Telegram WebApp designer; design = component-stack JSON) ---

// MiniAppMeta is a lightweight mini-app listing row (no design payload).
type MiniAppMeta struct {
	ID    string `json:"id"`
	BotID string `json:"bot_id"`
	Name  string `json:"name"`
}

// MiniApp is a full mini-app record including its component-stack design JSON.
// The design is opaque to the backend (the frontend owns its schema): the engine
// never renders it, so we persist it as-is.
type MiniApp struct {
	ID     string `json:"id"`
	BotID  string `json:"bot_id"`
	Name   string `json:"name"`
	Design string `json:"design"`
}

func (s *Store) CreateMiniApp(ctx context.Context, m MiniApp) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mini_apps (id, bot_id, name, design) VALUES (?, ?, ?, ?)`,
		m.ID, m.BotID, m.Name, m.Design)
	return err
}

func (s *Store) ListMiniApps(ctx context.Context, botID string) ([]MiniAppMeta, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, bot_id, name FROM mini_apps WHERE bot_id=? ORDER BY created_at`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MiniAppMeta
	for rows.Next() {
		var m MiniAppMeta
		if err := rows.Scan(&m.ID, &m.BotID, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) LoadMiniApp(ctx context.Context, id string) (MiniApp, error) {
	var m MiniApp
	err := s.db.QueryRowContext(ctx,
		`SELECT id, bot_id, name, design FROM mini_apps WHERE id=?`, id).
		Scan(&m.ID, &m.BotID, &m.Name, &m.Design)
	if err == sql.ErrNoRows {
		return MiniApp{}, fmt.Errorf("mini app %q not found", id)
	}
	return m, err
}

// SaveMiniApp updates a mini-app's name and design (bot ownership is immutable).
func (s *Store) SaveMiniApp(ctx context.Context, id, name, design string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE mini_apps SET name=?, design=? WHERE id=?`, name, design, id)
	return err
}

func (s *Store) DeleteMiniApp(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM mini_apps WHERE id=?`, id)
	return err
}

// --- mini app publications (hosted edition: designs served at /app/{slug}) ---
// Persistence for the publish flow; inert in this local build (which only designs
// and previews mini apps).

// Publication is a published mini app design as served at /app/{slug}.
type Publication struct {
	Slug        string `json:"slug"`
	BotID       string `json:"bot_id"`
	AppRef      string `json:"app_ref"`
	Name        string `json:"name"`
	Design      string `json:"design"`
	PublishedAt string `json:"published_at"`
}

// UpsertPublication publishes (or republishes) a design. slug is only used on
// first publish: a republish of the same (bot, app) updates the row in place and
// keeps its original slug, so the public URL survives. Returns the live slug.
func (s *Store) UpsertPublication(ctx context.Context, slug string, p Publication) (string, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mini_app_publications (slug, bot_id, app_ref, name, design)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(bot_id, app_ref) DO UPDATE SET
		   name         = excluded.name,
		   design       = excluded.design,
		   published_at = CURRENT_TIMESTAMP`,
		slug, p.BotID, p.AppRef, p.Name, p.Design)
	if err != nil {
		return "", err
	}
	var live string
	err = s.db.QueryRowContext(ctx,
		`SELECT slug FROM mini_app_publications WHERE bot_id=? AND app_ref=?`,
		p.BotID, p.AppRef).Scan(&live)
	return live, err
}

func (s *Store) PublicationBySlug(ctx context.Context, slug string) (Publication, error) {
	var p Publication
	err := s.db.QueryRowContext(ctx,
		`SELECT slug, bot_id, app_ref, name, design, published_at FROM mini_app_publications WHERE slug=?`, slug).
		Scan(&p.Slug, &p.BotID, &p.AppRef, &p.Name, &p.Design, &p.PublishedAt)
	if err == sql.ErrNoRows {
		return Publication{}, fmt.Errorf("publication %q not found", slug)
	}
	return p, err
}

// ListPublications returns a bot's publications without the design payload.
func (s *Store) ListPublications(ctx context.Context, botID string) ([]Publication, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT slug, bot_id, app_ref, name, published_at FROM mini_app_publications WHERE bot_id=? ORDER BY published_at`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Publication
	for rows.Next() {
		var p Publication
		if err := rows.Scan(&p.Slug, &p.BotID, &p.AppRef, &p.Name, &p.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeletePublication(ctx context.Context, botID, appRef string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM mini_app_publications WHERE bot_id=? AND app_ref=?`, botID, appRef)
	return err
}

// --- bot listing / lifecycle ---

// InsertBot creates a bot row owned by projectID (the graph itself is stored via
// SaveBot, whose upsert leaves project_id intact on later graph updates).
func (s *Store) InsertBot(ctx context.Context, projectID string, b *engine.Bot) error {
	graph, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO telegram_bots (id, project_id, token_ref, title, username, graph_schema)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		b.ID, projectID, b.TokenRef, b.Title, b.Username, string(graph))
	return err
}

func (s *Store) ListBots(ctx context.Context, projectID string) ([]BotMeta, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(project_id,''), COALESCE(title,''), COALESCE(username,''), COALESCE(status,'stopped'), COALESCE(client_ref,'')
		   FROM telegram_bots WHERE project_id=? ORDER BY created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BotMeta
	for rows.Next() {
		var m BotMeta
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.Title, &m.Username, &m.Status, &m.ClientRef); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetBotClientRef records the desktop-side bot id this server bot was deployed
// from (hosted edition; see the client_ref migration note in Open).
func (s *Store) SetBotClientRef(ctx context.Context, id, clientRef string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE telegram_bots SET client_ref=? WHERE id=?`, clientRef, id)
	return err
}

// DeleteBot removes a bot and its per-user state.
func (s *Store) DeleteBot(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM bot_user_states WHERE bot_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM bot_events WHERE bot_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mini_apps WHERE bot_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mini_app_publications WHERE bot_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM telegram_bots WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CountBots(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM telegram_bots`).Scan(&n)
	return n, err
}

// UpdateBotStatus sets a bot's lifecycle status (stopped|running|error|deployed).
func (s *Store) UpdateBotStatus(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE telegram_bots SET status=? WHERE id=?`, status, id)
	return err
}

// --- encrypted secrets (bot tokens) ---

func (s *Store) PutSecret(ctx context.Context, ref string, data []byte) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bot_secrets (ref, data) VALUES (?, ?)
		 ON CONFLICT(ref) DO UPDATE SET data = excluded.data`, ref, data)
	return err
}

func (s *Store) GetSecret(ctx context.Context, ref string) ([]byte, error) {
	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT data FROM bot_secrets WHERE ref=?`, ref).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("secret %q not found", ref)
	}
	return data, err
}

func (s *Store) DeleteSecret(ctx context.Context, ref string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM bot_secrets WHERE ref=?`, ref)
	return err
}
