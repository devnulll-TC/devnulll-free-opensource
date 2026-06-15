package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"devnulll/internal/bootstrap"
	"devnulll/internal/catalog"
	"devnulll/internal/engine"
	"devnulll/internal/mtproto"
	"devnulll/internal/secrets"
	"devnulll/internal/service"
)

// apiID and apiHash are the my.telegram.org credentials, baked into the binary at
// build time via -ldflags "-X main.apiID=... -X main.apiHash=...". Build your own
// at https://my.telegram.org to enable the one-button @BotFather wedge; without
// them AuthAvailable() is false and you connect bots with a manual token instead.
var (
	apiID   string
	apiHash string
)

// App is the Wails-bound desktop layer. It owns the assembled headless backend
// (bootstrap.App) and exposes a curated, JS-friendly surface — no context and no
// non-marshalable types leak to the frontend. The heavy graph/runtime logic
// lives in internal/*; this file only adapts it to Wails.
type App struct {
	ctx        context.Context
	dir        string
	boot       *bootstrap.App
	startupErr error

	loginMu sync.Mutex
	codeCh  chan string // serves the blocking MTProto Code() callback
}

func NewApp() *App { return &App{} }

// startup wires the backend once the Wails runtime context is available. Errors
// are stored (not fatal) so the UI can surface them instead of the window dying.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	dir, err := configDir()
	if err != nil {
		a.startupErr = err
		log.Printf("startup: config dir: %v", err)
		return
	}
	a.dir = dir
	boot, err := bootstrap.New(bootstrap.Config{
		DBPath:  filepath.Join(dir, "app.db"),
		KeyPath: filepath.Join(dir, "key"),
	})
	if err != nil {
		a.startupErr = err
		log.Printf("startup: bootstrap: %v", err)
		return
	}
	a.boot = boot
}

// shutdown releases backend resources when the window closes.
func (a *App) shutdown(context.Context) {
	if a.boot != nil {
		_ = a.boot.Close()
	}
}

// configDir returns ~/.config/devnulll (created if missing).
func configDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "devnulll")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// svc returns the service facade or a clear error if startup failed.
func (a *App) svc() (*service.Service, error) {
	if a.boot == nil {
		if a.startupErr != nil {
			return nil, fmt.Errorf("backend not ready: %w", a.startupErr)
		}
		return nil, fmt.Errorf("backend not ready")
	}
	return a.boot.Service, nil
}

// --- projects ---

func (a *App) CreateProject(name string) (service.Project, error) {
	s, err := a.svc()
	if err != nil {
		return service.Project{}, err
	}
	return s.CreateProject(a.ctx, name)
}

func (a *App) ListProjects() ([]service.Project, error) {
	s, err := a.svc()
	if err != nil {
		return nil, err
	}
	return s.ListProjects(a.ctx)
}

func (a *App) RenameProject(id, name string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.RenameProject(a.ctx, id, name)
}

func (a *App) DeleteProject(id string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.DeleteProject(a.ctx, id)
}

// --- bots ---

func (a *App) CreateBot(projectID, title string) (engine.Bot, error) {
	s, err := a.svc()
	if err != nil {
		return engine.Bot{}, err
	}
	return s.CreateBot(a.ctx, projectID, title)
}

func (a *App) ListBots(projectID string) ([]service.BotMeta, error) {
	s, err := a.svc()
	if err != nil {
		return nil, err
	}
	return s.ListBots(a.ctx, projectID)
}

func (a *App) DeleteBot(id string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.DeleteBot(a.ctx, id)
}

// ExportBot returns the bot as a shareable config JSON string.
func (a *App) ExportBot(id string) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	b, err := s.ExportBot(a.ctx, id)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ExportBotToFile exports the bot config and writes it to a user-chosen file via
// a native Save dialog. Returns the saved path, or "" if the user cancelled.
// This is the visible Free "export your bot's source" action.
func (a *App) ExportBotToFile(id string) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	data, err := s.ExportBot(a.ctx, id)
	if err != nil {
		return "", err
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           "Export bot config",
		DefaultFilename: id + ".json",
		Filters:         []wruntime.FileFilter{{DisplayName: "Bot config (*.json)", Pattern: "*.json"}},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil // cancelled
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// docsURL is the public knowledge base. OpenDocs opens it in the user's default
// browser (launching it if needed).
const docsURL = "https://devnulll.dev/docs"

// OpenDocs opens the online knowledge base in the default browser.
func (a *App) OpenDocs() {
	wruntime.BrowserOpenURL(a.ctx, docsURL)
}

// ImportBot loads a config JSON string into a project under a fresh id.
func (a *App) ImportBot(projectID, raw string) (engine.Bot, error) {
	s, err := a.svc()
	if err != nil {
		return engine.Bot{}, err
	}
	return s.ImportBot(a.ctx, projectID, []byte(raw))
}

// --- mini apps (Telegram WebApp designer; design = component-stack JSON) ---

// CreateMiniApp adds a mini app to a bot. design is the JSON-stringified
// component stack (the frontend owns its schema; the backend stores it as-is).
func (a *App) CreateMiniApp(botID, name, design string) (service.MiniApp, error) {
	s, err := a.svc()
	if err != nil {
		return service.MiniApp{}, err
	}
	return s.CreateMiniApp(a.ctx, botID, name, design)
}

func (a *App) ListMiniApps(botID string) ([]service.MiniAppMeta, error) {
	s, err := a.svc()
	if err != nil {
		return nil, err
	}
	return s.ListMiniApps(a.ctx, botID)
}

func (a *App) GetMiniApp(id string) (service.MiniApp, error) {
	s, err := a.svc()
	if err != nil {
		return service.MiniApp{}, err
	}
	return s.GetMiniApp(a.ctx, id)
}

func (a *App) SaveMiniApp(id, name, design string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.SaveMiniApp(a.ctx, id, name, design)
}

func (a *App) DeleteMiniApp(id string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.DeleteMiniApp(a.ctx, id)
}

// --- catalog / runtime ---

// GetCatalog returns the full block catalog for the UI palette.
func (a *App) GetCatalog() ([]catalog.Block, error) {
	s, err := a.svc()
	if err != nil {
		return nil, err
	}
	return s.GetCatalog(), nil
}

// LoadGraph returns the full bot graph as a JSON string. The canvas edits it as
// a plain JS object (node.data nests natively), avoiding Wails' awkward
// marshaling of json.RawMessage in the typed binding.
func (a *App) LoadGraph(id string) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	bot, err := s.GetBot(a.ctx, id)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(bot)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// SaveGraph persists an edited graph (JSON string of an engine.Bot). The service
// validates it via engine.Validate before saving.
func (a *App) SaveGraph(raw string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	var bot engine.Bot
	if err := json.Unmarshal([]byte(raw), &bot); err != nil {
		return fmt.Errorf("bad graph json: %w", err)
	}
	return s.SaveGraph(a.ctx, bot)
}

// --- sandbox (offline chat test of the saved graph) ---

func (a *App) SandboxStart(botID string) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	return s.StartSandbox(a.ctx, botID)
}

// SandboxSend feeds one simulated action and returns the produced effects as a
// JSON string (parsed on the frontend, like the graph).
func (a *App) SandboxSend(sid, kind, command, text, callback, webapp, payload string, amount int) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	effs, err := s.SandboxSend(a.ctx, sid, service.SandboxInput{
		Kind: kind, Command: command, Text: text, Callback: callback, WebAppData: webapp,
		Payload: payload, Amount: amount,
	})
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(effs)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (a *App) SandboxReset(sid string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.SandboxReset(sid)
}

func (a *App) SandboxStop(sid string) {
	if a.boot != nil {
		a.boot.Service.StopSandbox(sid)
	}
}

func (a *App) BotStatus(botID string) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	return s.BotStatus(botID), nil
}

// RunBot starts a bot live (long-polling against the real Bot API) using its
// stored token. Errors (e.g. no token attached) surface to the UI.
func (a *App) RunBot(botID string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.RunBot(a.ctx, botID)
}

// StopBot stops a live bot.
func (a *App) StopBot(botID string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	return s.StopBot(botID)
}

// BotHasToken reports whether a bot has a Telegram token attached (i.e. it has
// been connected to Telegram and can run live). The editor polls this to gate the
// Run vs. "Connect to Telegram" action.
func (a *App) BotHasToken(botID string) (bool, error) {
	s, err := a.svc()
	if err != nil {
		return false, err
	}
	b, err := s.GetBot(a.ctx, botID)
	if err != nil {
		return false, err
	}
	return b.TokenRef != "", nil
}

// BotAnalytics returns usage statistics for a locally-stored bot over the last
// `days` days (default 30 when days<=0).
func (a *App) BotAnalytics(botID string, days int) (service.AnalyticsSummary, error) {
	s, err := a.svc()
	if err != nil {
		return service.AnalyticsSummary{}, err
	}
	return s.Analytics(a.ctx, botID, days)
}

// --- bot identity (name / description / commands via Bot API) ---

// GetBotProfile returns the bot's current public identity as a JSON string
// (parsed on the frontend, like the graph). Requires an attached token.
func (a *App) GetBotProfile(botID string) (string, error) {
	s, err := a.svc()
	if err != nil {
		return "", err
	}
	p, err := s.GetBotProfile(a.ctx, botID)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// SetBotProfile writes the bot's identity (JSON string of service.Profile).
func (a *App) SetBotProfile(botID, profileJSON string) error {
	s, err := a.svc()
	if err != nil {
		return err
	}
	var p service.Profile
	if err := json.Unmarshal([]byte(profileJSON), &p); err != nil {
		return fmt.Errorf("bad profile json: %w", err)
	}
	return s.SetBotProfile(a.ctx, botID, p)
}

// SetBotAvatar opens a native file picker and sets the chosen image as the bot's
// avatar via @BotFather (the only mechanism — the Bot API can't set a bot's own
// photo). Requires an existing Telegram session: there is no interactive code
// prompt here, so a missing/expired session fails with a clear message. Blocks
// until BotFather confirms; the frontend shows a "setting…" state meanwhile.
func (a *App) SetBotAvatar(botID string) error {
	if a.boot == nil {
		return fmt.Errorf("backend not ready")
	}
	if !a.AuthAvailable() {
		return errors.New("Telegram API credentials are not baked into this build")
	}
	if !a.LoggedIn() {
		return errors.New("log in to Telegram first")
	}
	username, err := a.boot.Service.BotUsername(a.ctx, botID)
	if err != nil {
		return err
	}
	path, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:   "Choose an avatar image",
		Filters: []wruntime.FileFilter{{DisplayName: "Images (*.png;*.jpg;*.jpeg)", Pattern: "*.png;*.jpg;*.jpeg"}},
	})
	if err != nil {
		return err
	}
	if path == "" {
		return nil // cancelled
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	id, err := strconv.Atoi(apiID)
	if err != nil {
		return fmt.Errorf("bad baked apiID: %w", err)
	}
	sessionKey, err := secrets.LoadOrCreateKey(filepath.Join(a.dir, "session.key"))
	if err != nil {
		return fmt.Errorf("session key: %w", err)
	}
	client := &mtproto.Client{
		AppID:   id,
		AppHash: apiHash,
		Storage: mtproto.NewEncryptedStorage(filepath.Join(a.dir, "session.bin"), sessionKey),
		Auth: mtproto.Authenticator{
			Code: func(context.Context, string) (string, error) {
				return "", errors.New("Telegram session expired — log in again")
			},
		},
	}
	return client.SetBotAvatar(a.ctx, username, data)
}

// --- auto-BotFather wedge (Telegram login -> create bot in one button) ---

// AuthAvailable reports whether the build carries the product API credentials,
// so the UI can disable the one-button create with a clear message otherwise.
func (a *App) AuthAvailable() bool { return apiID != "" && apiHash != "" }

// LoggedIn reports whether a Telegram session already exists on disk, so the
// soft onboarding gate knows not to ask the user to log in again.
func (a *App) LoggedIn() bool {
	if a.dir == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(a.dir, "session.bin"))
	return err == nil && fi.Size() > 0
}

// Logout removes the local Telegram (MTProto) session so the user is no longer
// logged in. It only deletes the on-device session file — bots and their stored
// Bot API tokens keep working; the user just has to log in again to create more
// bots via @BotFather.
func (a *App) Logout() error {
	if a.dir == "" {
		return fmt.Errorf("backend not ready")
	}
	if err := os.Remove(filepath.Join(a.dir, "session.bin")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// botFatherToken logs the user into Telegram if needed and asks @BotFather for a
// fresh bot, returning its token. It emits "auth:need-code" while a login code is
// awaited (delivered back via SubmitLoginCode). Shared by StartCreateBot (mint a
// brand-new bot) and ConnectBot (attach a bot to an existing draft). When a
// session already exists, login is skipped, so phone/password may be empty.
func (a *App) botFatherToken(phone, password, name, username string) (string, error) {
	id, err := strconv.Atoi(apiID)
	if err != nil {
		return "", fmt.Errorf("bad baked apiID: %w", err)
	}
	sessionKey, err := secrets.LoadOrCreateKey(filepath.Join(a.dir, "session.key"))
	if err != nil {
		return "", fmt.Errorf("session key: %w", err)
	}

	a.loginMu.Lock()
	ch := make(chan string, 1)
	a.codeCh = ch
	a.loginMu.Unlock()

	client := &mtproto.Client{
		AppID:   id,
		AppHash: apiHash,
		Storage: mtproto.NewEncryptedStorage(filepath.Join(a.dir, "session.bin"), sessionKey),
		Auth: mtproto.Authenticator{
			Phone:    phone,
			Password: password,
			Code: func(ctx context.Context, channel string) (string, error) {
				wruntime.EventsEmit(a.ctx, "auth:need-code", channel)
				select {
				case code := <-ch:
					return code, nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			},
		},
	}
	return client.CreateBot(context.Background(), name, username)
}

// StartCreateBot drives the full wedge: log into Telegram (once), ask @BotFather
// for a fresh bot, then create the graph record and attach the token. Async;
// reports progress via Wails events:
//   - "auth:need-code"  — Telegram sent a login code; call SubmitLoginCode
//   - "auth:done"  <botID> — bot created and token stored
//   - "auth:error" <message>
//
// The raw token never reaches the frontend (stored encrypted via the service).
func (a *App) StartCreateBot(projectID, phone, password, name, username string) error {
	if a.boot == nil {
		return fmt.Errorf("backend not ready")
	}
	if !a.AuthAvailable() {
		return errors.New("Telegram API credentials are not baked into this build")
	}
	go func() {
		token, err := a.botFatherToken(phone, password, name, username)
		if err != nil {
			wruntime.EventsEmit(a.ctx, "auth:error", err.Error())
			return
		}
		bot, err := a.boot.Service.CreateBot(a.ctx, projectID, name)
		if err != nil {
			wruntime.EventsEmit(a.ctx, "auth:error", err.Error())
			return
		}
		if err := a.boot.Service.SetToken(a.ctx, bot.ID, token); err != nil {
			wruntime.EventsEmit(a.ctx, "auth:error", err.Error())
			return
		}
		wruntime.EventsEmit(a.ctx, "auth:done", bot.ID)
	}()
	return nil
}

// ConnectBot attaches a fresh @BotFather bot to an EXISTING draft, so a bot built
// offline (via "+ New bot") can go live. Same auth:* events as StartCreateBot;
// "auth:done" carries the same botID so the UI re-checks its token.
func (a *App) ConnectBot(botID, phone, password, name, username string) error {
	if a.boot == nil {
		return fmt.Errorf("backend not ready")
	}
	if !a.AuthAvailable() {
		return errors.New("Telegram API credentials are not baked into this build")
	}
	go func() {
		token, err := a.botFatherToken(phone, password, name, username)
		if err != nil {
			wruntime.EventsEmit(a.ctx, "auth:error", err.Error())
			return
		}
		if err := a.boot.Service.SetToken(a.ctx, botID, token); err != nil {
			wruntime.EventsEmit(a.ctx, "auth:error", err.Error())
			return
		}
		wruntime.EventsEmit(a.ctx, "auth:done", botID)
	}()
	return nil
}

// SubmitLoginCode delivers the login code the user typed to the waiting flow.
func (a *App) SubmitLoginCode(code string) {
	a.loginMu.Lock()
	ch := a.codeCh
	a.loginMu.Unlock()
	if ch != nil {
		select {
		case ch <- code:
		default:
		}
	}
}
