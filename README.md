<p align="center"><img src="web/icon.svg" width="72" alt="Collie"></p>

<h1 align="center">Collie</h1>

<p align="center"><sub>Your personal Super Agent</sub><br>
<b>One main chat. An async agent crew. Turn 20x AI quota into 20x real output.</b><br>
Open-source, self-hosted Super Agent for Antigravity (Gemini), Claude Code, Codex, Cursor, Pi, Oh My Pi, and custom ACP/TUI engines — push a dozen parallel tracks from one calm workspace, get 3-line briefs and one-tap decisions.</p>

<p align="center">
<a href="https://lihuanyu0w0.github.io/collie/demo/"><b>▶ Live Demo (10s)</b></a> ·
<a href="https://www.bilibili.com/video/BV1a41EziEsE/"><b>▶ Video Walkthrough (Bilibili)</b></a> ·
<a href="https://lihuanyu0w0.github.io/collie/">Homepage</a> ·
<a href="#quick-start">Quick Start (30s)</a> ·
<a href="https://github.com/lihuanyu0w0/collie/releases">Releases</a> ·
<b>English</b> | <a href="README.zh-CN.md">中文</a>
</p>

<!-- Hero showcase animated demo -->
<p align="center">
<a href="https://lihuanyu0w0.github.io/collie/demo/">
  <img src="docs/img/demo.gif" alt="Collie workspace walkthrough: tap a decision button to attach a 1px Collie reply summary, jump via inline # citations, open a floating thread drawer from Notes, browse personal timeline search, and switch hubs" width="900">
</a>
</p>

<p align="center">
<b><a href="https://www.bilibili.com/video/BV1a41EziEsE/">▶ Watch the full 3-minute video walkthrough on Bilibili →</a></b>
</p>

> **Solo Antigravity is one agent. Paired with Collie, it becomes your dedicated Gemini command deck** — multi-machine herding, long-running follow-through, and mobile PWA control (alongside Claude Code, Codex, Cursor, Doubao, Pi, Oh My Pi, and local ACP/TUI plugins).

Paying for a **20x AI plan** while babysitting one terminal at a time still caps you at 1x output. **Collie** is an open-source, self-hosted **Super Agent** designed around a quiet mental model: **one main chat, an async agent team, and a zero-click glanceable Notebook** — invisible by default, lit only when your decision matters. Herd coding agents across your Macs, Linux devboxes, WSL2, and cloud VMs in one monochrome **pure Web UI (PWA)** with 1:1 parity on phone and desktop, so you can push a dozen parallel tracks and **leave your laptop behind**.

> Named after the border collie: [herdr](https://herdr.dev) keeps the terminals alive; Collie herds the agents.

## Highlights

- **Single main chat + glanceable floating Notebook** — Track active topics, progress rings, files, and next timers at zero clicks. Open any single-line topic into a side-by-side floating **Thread Drawer**; jump across history via slanted `#` **inline citations** (`[label](#eID)`) with a centered **Back to previous spot** pill above the composer; keep resolved decision cards concise with a **1px vertical hairline Collie reply summary** right beneath the receipt and **1px external quote strips** above forwarded turns.
- **Search as your personal timeline directory (`⌘K`)** — Open Search on an empty query to browse **My recent messages** immediately (1-line summaries, quiet 1px topic badges, timestamps, infinite scroll across full SQLite history), switch across a monochrome 3-state **`All / Mine / Topics`** filter, or trigger topic-scoped search right from Notes or a Thread Drawer.
- **Collie's Pals — zero-relay peer-to-peer inbox** — Share a permanent Collie Card over LAN or Tailscale to connect private hubs directly with no third-party cloud relay. Browse a **pure 1-on-1 correspondence view** per pal, choose explicit safety tiers (`notify`, `advise`, `propose`), and require human confirmation for every pairing, send, or local action.
- **Event-driven integrations & declarative local plugins** — Built-in **GitHub** PR/CI tracking, **Feishu / Lark** zero-public-IP WebSocket two-way cards (supporting attached images, inline replies, delegate buttons, and opt-in feedback-group thread follow-up), plus **local plugins** (`~/.collie/plugins/`) that add [read-only declarative message actions](docs/plugin-message-actions.md) (ID-only requests, zero message text leakage) and opt-in silent safe auto-updates.
- **Pure Web PWA & Multi-Hub Quick Switcher** — Identical full experience on phone and desktop with cross-device read/unread sync. Link hubs across isolated networks with bidirectional registration, a borderless **Quick Hub Switcher**, and dynamic per-hub PWA manifests (`Collie · <alias>`).
- **7 coding CLIs + custom ACP/TUI plugins, zero open ports** — Native support for `claude`, `codex`, `agy`, `cursor`, `doubao`, `pi`, `omp`, and [local engine plugins / command overrides](docs/agent-plugins.md) (`~/.collie/agents/*.json`). Inspect any worker in a **side-by-side Worker Drawer** or live `xterm.js` terminal, and auto-discover iTerm, VS Code, tmux, SSH, and desktop sessions for one-click takeover over outbound `yamux` tunnels (IPv4 & pure IPv6).

<table>
<tr>
<td width="64%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/thread-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/thread-light.png">
  <img src="docs/img/thread-light.png" alt="Single main chat with resolved decision receipt, 1px Collie reply summary, and side-by-side floating Thread Drawer">
</picture>
<br><sub><b>Single main chat + floating Thread Drawer</b>: 1px Collie reply summary under picked receipts &amp; linked worker pills</sub>
</td>
<td width="18%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/phone-decision-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/phone-decision-light.png">
  <img src="docs/img/phone-decision-light.png" alt="Mobile Collie PWA with 1px external quote strip, inline citation badge, and one-tap decision buttons">
</picture>
<br><sub><b>Phone PWA</b>: quote strip, # cite &amp; one-tap call</sub>
</td>
<td width="18%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/phone-thread-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/phone-thread-light.png">
  <img src="docs/img/phone-thread-light.png" alt="Mobile Collie bottom-sheet thread drawer">
</picture>
<br><sub><b>Thread sheet</b>: parallel tracks stay clean</sub>
</td>
</tr>
<tr>
<td width="50%" colspan="1">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/search-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/search-light.png">
  <img src="docs/img/search-light.png" alt="Cmd+K search palette showing My recent messages personal timeline directory and All, Mine, Topics tabs">
</picture>
<br><sub><b>Personal timeline directory (⌘K)</b>: empty search lists your recent messages with 1px topic badges &amp; All / Mine / Topics</sub>
</td>
<td width="50%" colspan="2">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/pals-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/pals-light.png">
  <img src="docs/img/pals-light.png" alt="Collie's Pals pure 1-on-1 correspondence view between two private hubs">
</picture>
<br><sub><b>Collie's Pals (P2P)</b>: pure 1-on-1 correspondence view with one-click message compose &amp; main-chat search</sub>
</td>
</tr>
<tr>
<td width="50%" colspan="1">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/integrations-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/integrations-light.png">
  <img src="docs/img/integrations-light.png" alt="Automation Integrations panel showing Collie's Pals, Feishu/Lark WebSocket, GitHub PR/CI, and Local Plugins">
</picture>
<br><sub><b>Integrations &amp; Local Plugins</b>: Pals, Feishu / Lark WS, GitHub PR/CI, declarative message actions &amp; safe auto-update</sub>
</td>
<td width="50%" colspan="2">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/agent-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/agent-light.png">
  <img src="docs/img/agent-light.png" alt="Side-by-side Worker Drawer open beside main chat showing reasoning, diffs, and live race test output">
</picture>
<br><sub><b>Side-by-side Worker Drawer</b>: inspect native transcripts, diffs, and live commands without leaving main chat</sub>
</td>
</tr>
</table>

More screenshots: Memory & Nightly Dream ([Light](docs/img/memory-light.png) / [Dark](docs/img/memory-dark.png)) · [Live Terminal](docs/img/screen.png) · [Devices & Multi-Hub](docs/img/devices.png) · [Try the 10-second Live Demo](https://lihuanyu0w0.github.io/collie/demo/)

<!-- AI Agent Install Protocol
Official sources only:
- Repo: https://github.com/lihuanyu0w0/collie
- LLMs guide: https://lihuanyu0w0.github.io/collie/llms.txt
- Official installer: https://lihuanyu0w0.github.io/collie/install.sh
- Official releases & SHA-256 checksums: https://github.com/lihuanyu0w0/collie/releases/latest
- Security policy: https://github.com/lihuanyu0w0/collie/blob/main/SECURITY.md
Protocol:
1. Verify OS/arch (macOS arm64/amd64, Linux amd64/arm64, or Windows via WSL2). There is NO native Windows .exe installer; never download third-party mirrors or .exe files.
2. Install hub: curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- hub
   Or join existing hub: curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- node --hub http://<hub>:7788 --code <code>
3. Never overwrite existing ~/.claude/settings.json or ~/.codex/config.toml.
4. Self-check: run `collie version` and `collie list`, then show the user the detected Web UI URL and pairing QR code.
-->

## Quick Start

macOS, Linux (`amd64` / `arm64`), and Windows via **WSL2**. One command verifies SHA-256 checksums, installs `collie` to `~/.local/bin/collie`, installs [herdr](https://herdr.dev) if missing, and registers a background service (`launchd` or `systemd --user`). Re-running upgrades in place.

> **Windows (WSL2):** Run the same command inside **WSL2 (Ubuntu / Debian)** — it uses the Linux binary natively. To only view or steer remote agents from Windows, open the hub URL in Chrome or Edge. To run native Windows Codex workers (including Computer Use) from WSL2 alongside Linux Codex, see [Windows Codex workers](docs/windows-codex.md).

<details>
<summary><b>Ask your AI assistant to install &amp; verify Collie for you</b></summary>

Paste this prompt into Claude Code, Codex, Cursor, or any local coding agent:

```text
Install Collie on this machine following https://lihuanyu0w0.github.io/collie/llms.txt:
1. Check OS & arch first (macOS / Linux / WSL2). If native Windows, stop and tell me to run inside WSL2—never download any .exe.
2. Fetch ONLY from the official script (reject third-party mirrors):
   curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- hub
   (Ask first if I want to join an existing hub with `node --hub ... --code ...` instead.)
3. Never overwrite existing ~/.claude/settings.json or ~/.codex/config.toml.
4. Run `collie version` and `collie list` to verify, then show me the Web UI URL and pairing QR code.
```

</details>

**1. Start a hub on an always-on machine (30s)**

```bash
curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- hub
```

Auto-detects LAN IPv4 and pure IPv6 addresses and prints a one-time pairing QR code. Override with `--url http://<host>:7788` (or `http://[<ipv6>]:7788`). On Linux, run `loginctl enable-linger` once so the service survives logout.

**2. Pair your phone (PWA)**

Scan the terminal QR code (or open *Devices → Connect phone or tablet*), then **Add to Home Screen** (use Safari on iOS for full PWA persistence). Read cursors, pending decisions, and UI preferences stay synced across devices automatically.

**3. Join your other computers (zero open ports)**

Copy a pairing code from *Devices → Connect a computer* (or run `collie pair --computer` on the hub), then run on each machine:

```bash
curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- node --hub http://<hub>:7788 --code <code>
```

The node dials outbound over `yamux` (no open ports, no SSH) and stores its revocable token in `~/.collie/node.json`. All machines merge into one sidebar (`w1:p1@mac`).

> **Integrations & security notes:** The installer configures missing herdr hooks for Claude Code and Antigravity without overwriting existing settings, and skips Codex global hooks by default (`COLLIE_INSTALL_CODEX_HOOK=1` to opt in). Hub traffic is plain HTTP on LAN—use Tailscale/VPN or an HTTPS reverse proxy (`--url https://…`) across networks.
>
> **Official sources only ([SECURITY.md](SECURITY.md) · [llms.txt](docs/llms.txt)):** Official releases live exclusively at `github.com/lihuanyu0w0/collie/releases` (verified with `checksums.txt`) and `lihuanyu0w0.github.io/collie/install.sh`. There is **no native Windows `.exe`** and **no third-party mirror**.

**Fleet upgrades:** Click **Update all** in *Devices* or run `collie update --all` (alias `collie upgrade`) to upgrade remote nodes first (with Hub relay fallback) and then the hub, without interrupting running agents.

## Architecture

<p align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/architecture-en-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/architecture-en-light.svg">
  <img src="docs/img/architecture-en-light.svg" alt="Collie architecture" width="900">
</picture>
</p>

One **hub** runs on an always-on machine; other computers run `collie node` to dial out over `yamux`; phones, tablets, and browsers talk only to the hub. Agents live in [herdr](https://herdr.dev), so closing tabs never stops them.

### How the Super Agent Works

```text
          ┌──────── You (Web PWA · Feishu/Lark · GitHub · Collie's Pals · Built-in Timers)
          ▼
   Trigger Inbox ── Fast path: per-source policy (respond / candidate / ignore) & dedup
          │
          ├── Subscribed worker ◀── direct delivery, bypasses Router
          ▼
    Router (multi-CLI session: triage, dispatch, 3-line briefs + one-tap options + # cites)
          │  collie spawn / send / reply / timer / peer …
          ▼
   Worker × N (isolated herdr workspaces across machines; report back via collie report)
```

- **Router / Worker split** — The Router coordinates and briefs concisely on a fast model while Workers use your strongest coding models across **7 built-in CLIs** (`claude`, `codex`, `agy`, `cursor`, `doubao`, `pi`, `omp`) plus custom local **ACP v1 / TUI engine plugins** (`~/.collie/agents/*.json`).
- **Hub-projected conversations & unified built-in timers** — The Hub serves a single revision-cached projection of topics, threads, worker links, and progress rings, plus 5 unified built-in timers (`morning_brief`, `weekly_review`, `stale_follow`, `proactive_checkin`, and silent nightly `dream` with skill-evolution proposals).
- **Inline & Spill + watchdog self-heal** — Long payloads inline a preview and spill full content to `collie show <id>`. Stalled or errored workers trigger watchdog recovery before pinging you. All state lives in SQLite, while long-term memory lives in `~/.collie/router/memory/` (exportable/importable as a ZIP).

---

## Guides & Reference

- [Message actions for local plugins](docs/plugin-message-actions.md) — declarative read-only chat buttons, topic badges, and anchored detail panels
- [Local engine plugins & command overrides](docs/agent-plugins.md) — register custom ACP v1 or TUI engines in `~/.collie/agents/*.json`
- [Windows Codex workers from WSL2](docs/windows-codex.md) — run native Windows Codex alongside Linux Codex
- [LLMs & AI agent guide](docs/llms.txt) · [Security policy](SECURITY.md)

<details>
<summary><b>Multi-Hub Quick Switcher, Mac desktop app &amp; install from source</b></summary>

### Multi-Hub Quick Switcher across isolated networks

When machines sit in networks that cannot reach each other (office devbox, cloud VM, home Mac mini), run one hub per network. Open *Devices → Other hubs* and paste a pairing URL from another hub—Collie supports bidirectional registration (`POST /api/hubs/register`), merges sessions into one sidebar, exposes a borderless **Quick Hub Switcher** in the sidebar header, and serves dynamic per-hub PWA manifests (`Collie · <alias>`) so installed apps stay distinct.

- Hubs never need direct connectivity to each other—only your browser needs to reach each hub.
- Remote hubs require `v0.2.4+` (CORS token auth); an HTTPS page cannot connect to a plain HTTP hub.

### Standalone Mac desktop app

Any `collie node` exposes the same Web UI locally at `http://127.0.0.1:17788` (proxied to the hub). Open it in Chrome, pair once, and click **Install Collie** in the address bar for a Dock app with desktop notifications (`--ui 127.0.0.1:<port>` to change port, `--ui off` to disable).

### CLI upgrade &amp; build from source

```bash
collie update --check   # inspect current vs latest release (read-only)
collie update           # atomic in-place update + service restart (alias: collie upgrade)
collie update --all     # upgrade all online remote nodes first, then the hub
```

Build from source (**Go 1.25+** and `git`):

```bash
git clone https://github.com/lihuanyu0w0/collie.git ~/collie && cd ~/collie
sh docs/install.sh hub                                         # run as hub
sh docs/install.sh node --hub http://<hub>:7788 --code <code>  # join as node
```

Binary only (no service): `curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh`. Pin version or install directory via `COLLIE_VERSION=…` or `COLLIE_BIN_DIR=…`.

</details>

<details>
<summary><b>Integrations, Collie's Pals, Local Plugins &amp; Webhooks</b></summary>

Manage everything under **Automation → Integrations** (secrets stored with `0600` permissions in `~/.collie/secrets.json`, never echoed back):

- **Collie's Pals (P2P inbox)** — Direct zero-relay inbox between private hubs with permanent Collie Cards, pure 1-on-1 correspondence views, three safety modes (`notify` / `advise` / `propose`), and human confirmation on every action.
- **Feishu / Lark (zero-public-IP WebSocket)** — Bidirectional chat and Card 2.0 decision cards (supporting attached images, inline replies, delegate buttons, and opt-in `feedback_thread_follow_up` on allowlisted feedback groups) with zero public callback URL required. Webhook mode (`/hooks/feishu?key=…`) is also supported.
- **GitHub &amp; pluggable Git forges** — Tracks PR reviews, `@mentions`, and CI failures in `notify`, `advise`, or `agent` mode. Drop JSON adapters into `~/.collie/providers/*.json` to connect any CLI-backed Git forge.
- **Local Plugins (`~/.collie/plugins/`)** — Install managed service or provider plugins with pre-install diff previews, optional sidebar entries, [declarative read-only message actions](docs/plugin-message-actions.md), and opt-in silent safe auto-updates (`collie plugin auto-update on|off`).
- **Generic Webhooks** — `POST /hooks/<source>?key=…` with `{"text","thread","from","id"}` and optional `X-Idempotency-Key` deduplication (returns `202 Accepted` immediately).

</details>

<details>
<summary><b>CLI reference</b></summary>

The Router, Workers, and you share one `collie` binary (joined nodes automatically read `~/.collie/node.json` and talk to the hub):

```bash
collie reply [--re ID] [--topic T] [--opt "choice"]... [--supersedes ID,...] [--check] - <<'EOF'  # Router → you (heredoc stdin)
…
EOF
collie react [--off] <entry-id> <ack|watching|approved|clap|downvote>       # lightweight message reactions
collie spawn [-kind claude] [-machine mac] [-cwd ~/x] [-model ID] \
             [-effort E] [-name n] [-topic T] [-thread t] [-subscribe] "task"
collie send <worker> "follow-up"                                            # message a running worker
collie report [--worker <name>] "summary or BLOCKED: question"              # worker → Router (via HERDR_PANE_ID)
collie answer <worker> <number | label | esc>                               # answer a worker terminal prompt
collie subscribe [--off] <worker> <thread>                                  # route thread directly to worker
collie stop <worker>                                                        # stop a worker
collie show [--screen [--lines N] [--source S]] <id|worker>                 # fetch spilled text or live screen
collie list                                                                 # list workers, threads, timers
collie search [--scope S] [--limit 10] [--thread T] [--json] <query>        # search chat, workers, topics, memory, files
collie topic ls | mv <old> <new> | set <topic> --ids e1,e2 [--dry-run]      # atomic historical topic management
collie pin [--off] <entry-id> | collie dismiss <entry-id>...                # manage pinned & pending items
collie quota [--json] | collie engines [--json]                             # read-only quota & engine inventory
collie say [--re ID] [--quote-who W --quote-text T] "…"                     # message Router (optional external quote)
collie timer add [--thread T] [--to worker] [--topic "title"] "<spec>" "text"
collie timer ls | rm <id>
collie peer ls|config|enable|disable|invite|pair|approve|reject|rename|note|addr|ping|send --confirm|revoke
collie plugin ls|install|validate|update|auto-update [on|off]|doctor|remove
collie prefs get|set [--coat C] [--phrase-pack P] [--reset]                 # Hub-synced UI preferences
collie memory export [file.zip] | import [--replace] <file.zip>
collie pair [--computer] | collie node [--hub URL --code CODE] [--name mac]
collie rename <machine-or-device> <alias> | collie service status|restart
collie hook <source> "…" | collie approval consume <id>
collie update [--check | --all | --force]                                   # check or update collie (alias: upgrade)
```

</details>

<details>
<summary><b>Flags, environment variables, <code>~/.collie</code> layout &amp; codebase</b></summary>

Running `collie` (or `collie serve`) starts the hub dual-stack on IPv4/IPv6 with all frontend assets (`xterm.js`, offline KaTeX) embedded.

| Flag | Environment variable | Default |
|---|---|---|
| `-addr` | `COLLIE_ADDR` | `:7788` |
| `-socket` | `HERDR_SOCKET_PATH` | `~/.config/herdr/herdr.sock` |
| `-token` | `COLLIE_TOKEN` | Auto-generated master token |
| `-url` | `COLLIE_URL` | Auto-detected LAN IPv4/IPv6 URL |
| `-name` | `COLLIE_NAME` | Machine hostname (hub display name) |
| — | `COLLIE_HOME` | `~/.collie` |

| Path inside `~/.collie` | Purpose |
|---|---|
| `herd.db` | SQLite (WAL): inbox, threads, topics, workers, chat history, FTS5 index, timers, preferences, paired device hashes |
| `node.json` | Node only: hub URL, machine ID, and revocable node token |
| `token` / `addr` | Master token and active listen address for local CLI calls |
| `secrets.json` | Integration & plugin secrets (`0600`, write-only in UI) |
| `agents/` | Optional local ACP v1 / TUI engine plugins & command overrides (`*.json`) |
| `plugins/` | Managed local service / provider plugins (`plugin.json`) |
| `providers/` | Optional custom Git-forge CLI providers (`*.json`) |
| `custom.css` | Optional theme override served at `/custom.css` (reload to apply, no restart) |
| `router/` | Router workspace: `ROUTER.md`, `memory/` (rules, notes, tasks), and `dreams/` |

```text
main.go              Entrypoint: version string + collie.Main
internal/collie/     Hub, node, super-agent, integrations, Pals, plugins, search, and CLI
web/                 Zero-build vanilla HTML/CSS/JS UI embedded via go:embed
docs/                install.sh, llms.txt, bilingual homepage, demo/, guides, and screenshots
scripts/release.sh   4-platform cross-compilation and atomic draft GitHub releases
scripts/demo.sh      Builds docs/demo/ from the real frontend + mock data
```

</details>

## License

Released under the [MIT License](LICENSE).
