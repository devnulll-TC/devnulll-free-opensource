-- dev>nulll local store (modernc.org/sqlite, CGO-free).
-- Apply WAL at runtime for concurrent reads:
--   PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL;

-- Projects group bots in the constructor (Free tier is limited to a few).
CREATE TABLE IF NOT EXISTS projects (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Configured bots. graph_schema holds the full engine.Config JSON for the bot.
CREATE TABLE IF NOT EXISTS telegram_bots (
    id           TEXT PRIMARY KEY,
    project_id   TEXT,                    -- owning project (NULL for standalone, e.g. cloud-worker)
    token_ref    TEXT NOT NULL,           -- ref into encrypted token store, not the raw token
    title        TEXT,
    username     TEXT,
    graph_schema TEXT NOT NULL,
    status       TEXT DEFAULT 'stopped',  -- stopped | running | deployed
    created_at   DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_bots_project ON telegram_bots (project_id);

-- Encrypted secrets (bot tokens) at rest. data = AES-256-GCM(nonce||ciphertext).
CREATE TABLE IF NOT EXISTS bot_secrets (
    ref  TEXT PRIMARY KEY,
    data BLOB NOT NULL
);

-- Mini Apps (Telegram WebApp) designed for a bot. design holds the no-code
-- component-stack JSON, opaque to the engine (Free tier is design + preview only,
-- live HTTPS publishing is a later Paid/server phase).
CREATE TABLE IF NOT EXISTS mini_apps (
    id         TEXT PRIMARY KEY,
    bot_id     TEXT NOT NULL,
    name       TEXT NOT NULL,
    design     TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_miniapps_bot ON mini_apps (bot_id);

-- Published Mini Apps (control-plane only, Paid). Each row is a frozen copy of
-- the designer JSON served publicly at /app/{slug}. slug is random hex, so the
-- URL is unguessable. app_ref ties back to the desktop mini app id -- the
-- UNIQUE pair keeps the slug stable across republishes of the same app.
CREATE TABLE IF NOT EXISTS mini_app_publications (
    slug         TEXT PRIMARY KEY,
    bot_id       TEXT NOT NULL,
    app_ref      TEXT NOT NULL,
    name         TEXT NOT NULL,
    design       TEXT NOT NULL,
    published_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (bot_id, app_ref)
);

CREATE INDEX IF NOT EXISTS idx_pubs_bot ON mini_app_publications (bot_id);

-- Per-user finite-state-machine position inside a bot.
CREATE TABLE IF NOT EXISTS bot_user_states (
    bot_id          TEXT,
    user_id         INTEGER,
    current_node_id TEXT,
    context_data    TEXT,                 -- session vars (name, cart, balance) as JSON
    updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (bot_id, user_id)
);

-- Usage-analytics events: one row per meaningful interaction (message, command,
-- callback, payment). Powers the analytics panel. amount holds Stars (XTR) on
-- payment rows, 0 otherwise. created_at is written explicitly as UTC RFC3339.
CREATE TABLE IF NOT EXISTS bot_events (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    bot_id     TEXT NOT NULL,
    user_id    INTEGER NOT NULL,
    kind       TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    amount     INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_events_bot_time ON bot_events (bot_id, created_at);
CREATE INDEX IF NOT EXISTS idx_events_bot_user ON bot_events (bot_id, user_id);
