// Package service is the application facade between the engine/storage and the
// UI. It exposes CRUD for projects/bots/graphs, the block catalog and offline
// sandbox sessions as plain, JSON-friendly Go methods — deliberately free of any
// Wails dependency so it stays headless-testable. The desktop layer (app.go)
// will later bind these methods; live bot lifecycle is delegated to a Runtime
// (pillar 3) via the port in runtime.go.
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"devnulll/internal/catalog"
	"devnulll/internal/database"
	"devnulll/internal/engine"
)

// Errors the UI can branch on.
var (
	ErrFreeLimit          = errors.New("free tier limit reached")
	ErrRuntimeUnavailable = errors.New("live runtime not available yet")
)

// Limits is the per-instance ceiling on projects and bots. A field set to 0 (or
// less) means unlimited. Overridable (tests, or a custom build — see SetLimits).
type Limits struct {
	MaxProjects int
	MaxBots     int
}

// DefaultLimits leaves projects and bots unlimited in this open build. (The hosted
// edition caps its free tier by injecting tighter limits via SetLimits.)
var DefaultLimits = Limits{MaxProjects: 0, MaxBots: 0}

// Re-exported storage DTOs so callers depend only on the service package.
type (
	Project     = database.Project
	BotMeta     = database.BotMeta
	MiniApp     = database.MiniApp
	MiniAppMeta = database.MiniAppMeta
	Publication = database.Publication
)

// Service is the UI-facing facade.
type Service struct {
	store   *database.Store
	limits  Limits
	runtime Runtime    // nil until pillar 3 wires it
	tokens  TokenStore // nil until a token store is wired

	mu        sync.Mutex
	sandboxes map[string]*sandboxSession
}

// TokenStore persists bot tokens encrypted at rest (impl: secrets.Store).
type TokenStore interface {
	Put(ctx context.Context, ref, token string) error
	Get(ctx context.Context, ref string) (string, error)
	Delete(ctx context.Context, ref string) error
}

// SetTokens wires the encrypted token store.
func (s *Service) SetTokens(ts TokenStore) { s.tokens = ts }

// SetToken stores a bot's token (encrypted) and records its ref on the config.
// The raw token never enters the graph, so exports stay safe to share.
func (s *Service) SetToken(ctx context.Context, botID, token string) error {
	if s.tokens == nil {
		return errors.New("token store not wired")
	}
	b, err := s.store.LoadBot(ctx, botID)
	if err != nil {
		return err
	}
	ref := botID
	if err := s.tokens.Put(ctx, ref, token); err != nil {
		return err
	}
	b.TokenRef = ref
	return s.store.SaveBot(ctx, b)
}

func New(store *database.Store) *Service {
	return &Service{store: store, limits: DefaultLimits, sandboxes: map[string]*sandboxSession{}}
}

// SetLimits overrides the default Limits (tests / custom builds).
func (s *Service) SetLimits(l Limits) { s.limits = l }

// --- projects ---

func (s *Service) CreateProject(ctx context.Context, name string) (Project, error) {
	n, err := s.store.CountProjects(ctx)
	if err != nil {
		return Project{}, err
	}
	if s.limits.MaxProjects > 0 && n >= s.limits.MaxProjects {
		return Project{}, fmt.Errorf("%w: up to %d projects", ErrFreeLimit, s.limits.MaxProjects)
	}
	id := newID()
	if err := s.store.CreateProject(ctx, id, name); err != nil {
		return Project{}, err
	}
	return Project{ID: id, Name: name}, nil
}

func (s *Service) ListProjects(ctx context.Context) ([]Project, error) {
	return s.store.ListProjects(ctx)
}

func (s *Service) RenameProject(ctx context.Context, id, name string) error {
	return s.store.RenameProject(ctx, id, name)
}

func (s *Service) DeleteProject(ctx context.Context, id string) error {
	return s.store.DeleteProject(ctx, id)
}

// --- bots / graphs ---

// CreateBot adds a bot to a project, seeded with a minimal valid starter graph
// (/start → "Hello!") so it is immediately runnable in the sandbox.
func (s *Service) CreateBot(ctx context.Context, projectID, title string) (engine.Bot, error) {
	n, err := s.store.CountBots(ctx)
	if err != nil {
		return engine.Bot{}, err
	}
	if s.limits.MaxBots > 0 && n >= s.limits.MaxBots {
		return engine.Bot{}, fmt.Errorf("%w: up to %d bots", ErrFreeLimit, s.limits.MaxBots)
	}
	bot := starterBot(newID(), title)
	if err := s.store.InsertBot(ctx, projectID, &bot); err != nil {
		return engine.Bot{}, err
	}
	return bot, nil
}

func (s *Service) ListBots(ctx context.Context, projectID string) ([]BotMeta, error) {
	return s.store.ListBots(ctx, projectID)
}

func (s *Service) GetBot(ctx context.Context, id string) (engine.Bot, error) {
	b, err := s.store.LoadBot(ctx, id)
	if err != nil {
		return engine.Bot{}, err
	}
	return *b, nil
}

// SaveGraph validates the graph and persists it (project ownership is preserved
// by the store's upsert).
func (s *Service) SaveGraph(ctx context.Context, b engine.Bot) error {
	if err := engine.Validate(&engine.Config{SchemaVersion: engine.SchemaVersion, Bots: []engine.Bot{b}}); err != nil {
		return fmt.Errorf("invalid graph: %w", err)
	}
	// The graph editor doesn't carry backend-owned identity fields (token ref and
	// the BotFather username), so a save must not wipe them. Carry over whatever
	// is already stored for this bot.
	if existing, err := s.store.LoadBot(ctx, b.ID); err == nil {
		b.TokenRef = existing.TokenRef
		if b.Username == "" {
			b.Username = existing.Username
		}
	}
	return s.store.SaveBot(ctx, &b)
}

func (s *Service) DeleteBot(ctx context.Context, id string) error {
	return s.store.DeleteBot(ctx, id)
}

// --- export / import (Free: own your source) ---

// ExportBot returns the bot as a self-contained engine.Config JSON.
func (s *Service) ExportBot(ctx context.Context, id string) ([]byte, error) {
	b, err := s.store.LoadBot(ctx, id)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(engine.Config{SchemaVersion: engine.SchemaVersion, Bots: []engine.Bot{*b}}, "", "  ")
}

// ImportBot loads a config JSON into a project under a fresh id.
func (s *Service) ImportBot(ctx context.Context, projectID string, raw []byte) (engine.Bot, error) {
	cfg, err := engine.Load(raw)
	if err != nil {
		return engine.Bot{}, err
	}
	if err := engine.Validate(cfg); err != nil {
		return engine.Bot{}, fmt.Errorf("invalid config: %w", err)
	}
	if len(cfg.Bots) == 0 {
		return engine.Bot{}, errors.New("config has no bots")
	}
	n, err := s.store.CountBots(ctx)
	if err != nil {
		return engine.Bot{}, err
	}
	if s.limits.MaxBots > 0 && n >= s.limits.MaxBots {
		return engine.Bot{}, fmt.Errorf("%w: up to %d bots", ErrFreeLimit, s.limits.MaxBots)
	}
	bot := cfg.Bots[0]
	bot.ID = newID() // fresh id so an import never clobbers an existing bot
	if err := s.store.InsertBot(ctx, projectID, &bot); err != nil {
		return engine.Bot{}, err
	}
	return bot, nil
}

// ReplaceBot overwrites an existing bot's graph with a config JSON, keeping its
// id (and thus its token ref, project ownership and per-user state). Unlike
// ImportBot it mints no fresh id and is exempt from the bot limit, because it
// never adds a bot. It backs the hosted edition's in-place redeploy and is not
// exercised by this local build.
func (s *Service) ReplaceBot(ctx context.Context, botID string, raw []byte) (engine.Bot, error) {
	cfg, err := engine.Load(raw)
	if err != nil {
		return engine.Bot{}, err
	}
	if err := engine.Validate(cfg); err != nil {
		return engine.Bot{}, fmt.Errorf("invalid config: %w", err)
	}
	if len(cfg.Bots) == 0 {
		return engine.Bot{}, errors.New("config has no bots")
	}
	bot := cfg.Bots[0]
	bot.ID = botID
	if err := s.SaveGraph(ctx, bot); err != nil {
		return engine.Bot{}, err
	}
	return bot, nil
}

// SetBotClientRef links a server-side bot back to the desktop bot it was deployed
// from (hosted edition only; unused in this local build).
func (s *Service) SetBotClientRef(ctx context.Context, botID, clientRef string) error {
	return s.store.SetBotClientRef(ctx, botID, clientRef)
}

// --- mini apps (Free: design + preview; the design JSON is opaque here) ---

// CreateMiniApp adds a mini app to a bot with the given component-stack design.
func (s *Service) CreateMiniApp(ctx context.Context, botID, name, design string) (MiniApp, error) {
	m := MiniApp{ID: newID(), BotID: botID, Name: name, Design: design}
	if err := s.store.CreateMiniApp(ctx, m); err != nil {
		return MiniApp{}, err
	}
	return m, nil
}

func (s *Service) ListMiniApps(ctx context.Context, botID string) ([]MiniAppMeta, error) {
	return s.store.ListMiniApps(ctx, botID)
}

func (s *Service) GetMiniApp(ctx context.Context, id string) (MiniApp, error) {
	return s.store.LoadMiniApp(ctx, id)
}

func (s *Service) SaveMiniApp(ctx context.Context, id, name, design string) error {
	return s.store.SaveMiniApp(ctx, id, name, design)
}

func (s *Service) DeleteMiniApp(ctx context.Context, id string) error {
	return s.store.DeleteMiniApp(ctx, id)
}

// --- mini app publications ---
// Publishing serves a designed mini app over HTTPS (at /app/{slug}) and is a
// feature of the hosted edition. These methods persist the publication records
// for it; this local build only designs and previews mini apps, so they stay
// inert here.

// PublishMiniApp upserts a publication for (botID, appRef) and returns its slug
// (stable across republishes; a fresh unguessable one on first publish).
func (s *Service) PublishMiniApp(ctx context.Context, botID, appRef, name, design string) (string, error) {
	return s.store.UpsertPublication(ctx, newSlug(), database.Publication{
		BotID: botID, AppRef: appRef, Name: name, Design: design,
	})
}

func (s *Service) PublicationBySlug(ctx context.Context, slug string) (Publication, error) {
	return s.store.PublicationBySlug(ctx, slug)
}

func (s *Service) ListPublications(ctx context.Context, botID string) ([]Publication, error) {
	return s.store.ListPublications(ctx, botID)
}

func (s *Service) DeletePublication(ctx context.Context, botID, appRef string) error {
	return s.store.DeletePublication(ctx, botID, appRef)
}

// --- catalog ---

// GetCatalog returns the full block catalog for the UI palette/property editor.
func (s *Service) GetCatalog() []catalog.Block { return catalog.All() }

// --- helpers ---

// starterBot is the minimal valid graph a new bot ships with.
func starterBot(id, title string) engine.Bot {
	if title == "" {
		title = "New bot"
	}
	const start, hello = "n_start", "n_hello"
	return engine.Bot{
		ID:        id,
		Title:     title,
		StartNode: start,
		Nodes: map[string]engine.Node{
			start: {ID: start, Type: engine.NodeTriggerCommand, Data: mustJSON(engine.TriggerCommandData{Command: "/start"}), Next: map[string]string{engine.OutDefault: hello}},
			hello: {ID: hello, Type: engine.NodeSendMessage, Data: mustJSON(engine.SendMessageData{Text: "Hello!"})},
		},
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// newID returns a short random hex id.
func newID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// newSlug returns a public-URL slug. 9 random bytes (18 hex chars): long enough
// that the URL is unguessable, which is the publication's only access control.
func newSlug() string {
	var b [9]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
