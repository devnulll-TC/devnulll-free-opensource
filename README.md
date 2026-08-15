<p align="center">
  <img src="./og.png" alt="dev>nulll — open-source Telegram bot builder" width="100%">
</p>

> **Status: archived — frozen snapshot (15 June 2026).**
> This repository still builds and runs, and it stays public under AGPL-3.0.
> It is simply no longer updated: development continues in a private monorepo,
> so issues and pull requests are not accepted here. Treat the code as a
> released snapshot of the open-source edition, not as the current codebase.

# dev>nulll — open-source Telegram bot builder

A desktop app for building polished Telegram bots on a visual flow canvas — design
your bot's logic block by block, test it offline in a built-in sandbox, then run it
live with your own bot token. No code required (but a JavaScript block is there when
you want it).

This repository is the **free, open-source edition** of
[dev>nulll](https://devnulll.dev) — a fully working showcase of what the project
does, released under the **AGPL-3.0** license. It runs entirely on your machine.
A commercial **Pro** edition adds a hosted backend and more (see below).

## Features

- **Visual flow editor** — drag blocks onto a canvas, wire them by outcome, branch
  on conditions. 35+ blocks: triggers, messages, media, keyboards, input collection,
  logic, variables, HTTP requests, and a sandboxed JavaScript block.
- **Telegram Stars payments** — sell digital goods right inside your bot (invoice,
  payment trigger, refund). Money flows directly to you via Telegram; nothing is
  proxied through any server.
- **Mini App designer** — a no-code, component-stack builder with a live phone
  preview (design and preview run locally).
- **Offline sandbox** — chat-test the whole flow without connecting to Telegram.
- **One-button bot creation** *(optional)* — log into Telegram in-app and have
  @BotFather mint a bot for you, token attached automatically (see Telegram API
  credentials below).
- **Local analytics** — usage stats for bots you run on this machine.
- **Own your source** — export any bot to a portable JSON config at any time.
- **No artificial limits** — create as many bots and projects as you want. This
  open build ships with no cap on them (it's open source — the hosted edition is
  what limits its own free tier).

## dev>nulll Pro

The open-source edition here is the complete **local** builder — a demonstration of
how the project works. **dev>nulll Pro** is the paid, hosted edition that adds
everything which needs a server behind it:

- **24/7 hosted deployment** — ship a bot to a managed VPS in one click; it runs
  around the clock even with your computer turned off.
- **Per-bot Docker isolation** — every deployed bot runs in its own
  resource-capped container.
- **Incoming webhooks** — trigger your bot's flows from any external service, no
  code required.
- **Public REST API** — manage bots, read analytics, and edit flows
  programmatically.
- **Mini App publishing** — host your designed Mini App on HTTPS and wire it to the
  bot's menu button automatically.
- **Image & asset hosting** — upload media once and serve it over HTTPS for both
  bots and Mini Apps.
- **Server-side analytics** for your always-on bots.
- **Revenue tracking** across every bot you run, with a dedicated billing bot.
- **Accounts & subscription** — Telegram login, billing via Telegram Stars
  (recurring) or crypto (USDT / TON).

Learn more at **[devnulll.dev](https://devnulll.dev)** · Documentation:
**[devnulll.dev/docs](https://devnulll.dev/docs)**

## Building

Requires [Go](https://go.dev) 1.25+, [Node.js](https://nodejs.org) 18+, and the
[Wails v2](https://wails.io) toolchain (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`).
On Linux you also need `libwebkit2gtk-4.1-dev` and `libgtk-3-dev`.

```sh
wails dev      # live-reload development
wails build    # produce a redistributable binary in build/bin
```

### Telegram API credentials (optional)

The one-button "create a bot via Telegram" flow logs in over MTProto and talks to
@BotFather for you. That needs your own Telegram API credentials. Create an app at
[my.telegram.org](https://my.telegram.org), then bake them in at build time:

```sh
wails build -ldflags "-X main.apiID=YOUR_API_ID -X main.apiHash=YOUR_API_HASH"
```

Without them the app still works — you just connect a bot by pasting a token you got
from [@BotFather](https://t.me/BotFather) yourself, instead of the one-button flow.

## Getting started

Once you've built and launched the app:

1. **Add a bot.** Either log into Telegram in-app and let @BotFather create one for
   you (needs the API credentials above), or paste a bot token you already have
   from [@BotFather](https://t.me/BotFather).
2. **Build the flow.** Drag blocks from the palette onto the canvas and connect
   them by outcome. `/start` is the usual entry point.
3. **Test it offline.** Open the sandbox and chat with your bot without touching
   Telegram — no token required to try the logic.
4. **Run it live.** Hit Run; the bot long-polls Telegram and works for as long as
   the app stays open. Create as many bots as you like — there's no limit.

Full documentation: **[devnulll.dev/docs](https://devnulll.dev/docs)**.

## License

[AGPL-3.0](./LICENSE). If you run a modified version as a network service, you must
make your modified source available to its users.
