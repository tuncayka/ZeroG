<p align="center">
  <img src="./docs/assets/zerog-banner.jpg" alt="ZeroG — Mobile PWA for Local Antigravity over Tailscale" width="100%">
</p>

<p align="center">
  <a href="https://github.com/tuncayka/ZeroG/actions/workflows/ci.yml"><img src="https://github.com/tuncayka/ZeroG/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.24+">
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-PolyForm%20Noncommercial%201.0-6366f1" alt="PolyForm Noncommercial 1.0.0"></a>
  <a href="https://github.com/sponsors/tuncayka"><img src="https://img.shields.io/badge/Sponsor-%E2%9D%A4-ea4aaa?logo=github-sponsors&logoColor=white" alt="Sponsor"></a>
</p>

# ZeroG — Tailscale Remote Mobile for Antigravity

**ZeroG** is a **zero-dependency Go + Mobile PWA** that lets you securely access your local **Google Antigravity** environment from your iPhone or any mobile device over your private **Tailscale** network.

---

## Why ZeroG?

* **Full mobile control while away from your desk:** Access your local projects, chat history, source files, generated videos/images, Git diffs, and interactive terminal right from your phone.
* **Private by design:** Connects exclusively over your encrypted **Tailscale (Tailnet)** WireGuard network via Tailscale Serve—no router port forwarding, no ngrok, and no public internet exposure.
* **Zero third-party dependencies:** Built purely with the Go standard library and vanilla HTML/CSS/JS—no Node/npm packages or external Go modules. Compiles to a single native binary (`./antigravity-mobile`) using ~15–20 MB of RAM.

---

## Features

### Project Sidebar & Chat Management
* **Project-Based Sidebar:** Lists your real projects under `~/projects/apps/` and their associated Antigravity chats under collapsible headers. The most recently active chat always appears at the top, while test, shadow, and internal goal/task records are automatically filtered out.
* **+ New Project & Rename Chat:** Create a new `~/projects/apps/<project-name>` workspace, start a fresh chat, and rename chat titles directly from your phone.
* **Fast History & Pagination:** Opens multi-thousand-message transcripts instantaneously with the latest 80 messages, with an **"↑ Load older messages"** button to page back through history on demand.

### Fluid Mobile Chat & Background Execution
* **Direct Antigravity Desktop Sync (ACP):** Communicates over the official `agy acp --app-data-dir antigravity` (Agent Client Protocol) JSON-RPC 2.0 interface so mobile messages sync directly with your native Antigravity Desktop sessions.
* **Interactive Mobile Permission Approvals:** When the agent requests approval for an action, ZeroG displays an instant **Allow / Deny** card and sends a Web Push notification.
* **Detached Background Execution (`ChatJob`):** Sent messages run in detached background jobs on the host. Locking your iPhone or switching apps will never interrupt execution—when you return, the UI automatically reconnects to the live stream.
* **Message Footer & Error Recovery:** Every user and model message includes a **timestamp** and one-tap **Copy** (plus **Reuse** on user messages to pull text back into the composer). Failed messages include a **↻ Retry** button.
* **Message Queue & Desktop Handoff:** Queue follow-up messages while the agent is still running (with a **Send Now** option) and seamlessly hand off conversation context back to Antigravity Desktop.
* **Active Model, Effort, Mode & `/` Slash Menu:** Above the composer you get a one-tap **Model** picker showing the active model, synced **Effort** (`Low` / `Med` / `High` / `XHigh`), **Mode** (`Auto` / `Plan` / `Accept Edits`), and a quick **`/` slash command menu** (`/plan`, `/swarm`, `/grill-me`, `/compact`, `/goal`, `/boost`, `/learn`).
* **Smart Image/File Upload & Media Budget Guard:** Attach or paste files up to 25 MB. Large screenshots are compressed client-side in the browser, iPhone `.heic`/`.heif` photos are converted server-side to compact JPEG on macOS via built-in `sips`, and a **24 MB inline media budget guard** automatically guides videos and >2 MB files through `read_file` instead of overflowing inline context.
* **In-App Media & Document Viewer:** Local images, videos, and code/Markdown links open right inside ZeroG's built-in lightbox, video player, or document modal without leaving the app (with direct iOS PWA download/save support).
* **Live Tail:** Automatically streams new steps from active desktop sessions with a green **Live** indicator in the top bar.

### 4-Tab Right Panel (Agent Manager)
Open via the top-bar **Project Panel** button (or by swiping from the right edge). Includes a built-in **Project Picker** in the header that defaults to your most recently active project:
1. **📁 Files:** Browse the active project's (`~/projects/apps/<project>`) directory tree, read code and Markdown files, and preview images/videos.
2. **🎬 Media:** View both chat outputs and project-generated images or `.mp4` / `.mov` / `.webm` videos with full iPhone Safari HTTP `Range` streaming support.
3. **🔀 Git:** Inspect the active branch, modified files list, and color-coded unified diffs.
4. **💻 Interactive PTY Terminal:** Pure Go stdlib macOS PTY allocation (with pipe fallback on other Unix systems) supporting interactive workflows (`gh auth login`, `read`, `y/n`, `Ctrl+C`, `Ctrl+D`, arrow keys). Processes survive app switches—even if you leave the app to copy a token or code, ZeroG automatically reconnects to the SSE stream when you return.

### Notifications, Usage & Localization
* **🔔 Web Push Notifications:** Pure Go stdlib VAPID + RFC 8291 encrypted Web Push. Notifies your iPhone when a task finishes or needs approval, and tapping the notification **deep-links directly to that chat**.
* **📊 Token Usage Stats:** Aggregates local Antigravity transcripts into **Last 5 Hours**, **Last 24 Hours**, **Last 7 Days**, **Active Chat**, **Total** (input/output/cache ratios), and **Per-Project** breakdowns, plus captured `429` rate-limit alerts.
* **🌐 Bilingual UI (English & Turkish):** Full **English** and **Turkish** interface, switchable anytime in Settings.

---

## Quick Start

### 1. Prerequisites

* **Go 1.24+** (no external Go modules required)
* **`sqlite3` CLI** (pre-installed on macOS; on Linux, `sudo apt install sqlite3` or equivalent)
* **Google Antigravity (`agy` CLI)** installed and signed in on the host machine
* **Tailscale** installed and signed into the same Tailnet on both the host machine and your mobile device

### 2. Install & Run

```bash
git clone https://github.com/tuncayka/ZeroG.git
cd ZeroG

# Optional: customize projects directory, port, or Tailscale URL
cp .env.example .env

./start_zerog.sh start     # Builds and starts in the background (127.0.0.1:3847)
./start_zerog.sh status    # Shows process status and access URLs
./start_zerog.sh logs      # Follows live server logs
./start_zerog.sh restart   # Restarts the background server
./start_zerog.sh rebuild   # Rebuilds the Go binary and restarts
./start_zerog.sh stop      # Stops the background server
```

Alternatively, run in the foreground in a single terminal session:

```bash
./start.sh
```

Local access on the host machine is available immediately at `http://127.0.0.1:3847`.

### 3. Tailscale Serve Setup (One-Time)

With **Tailscale** active on both your host and phone, expose the local port as HTTPS strictly inside your Tailnet:

```bash
# macOS (Tailscale app bundle CLI)
/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --bg 3847

# Linux / CLI-installed Tailscale
tailscale serve --bg 3847
```

Useful Tailscale Serve commands:
* Check status: `tailscale serve status`
* Stop serving: `tailscale serve --https=443 off`

> **Security Requirement:** Enable **HTTPS certificates** in your Tailscale admin console, and ensure **Tailscale Funnel** remains **OFF**. Never expose ZeroG to the public internet.

### 4. iPhone PWA Install & Push Notifications

1. Ensure the **Tailscale** app is connected on your iPhone.
2. Open your Tailscale Serve URL in **Safari** (e.g. `https://<device-name>.<tailnet-name>.ts.net/`).
3. Tap **Share (↑) → Add to Home Screen** to install **ZeroG** as a standalone PWA.
4. Launch ZeroG from your **Home Screen icon**, tap **Settings (⚙)** in the top right, enable **Push Notifications**, and verify with **Test Notification**.

### 5. Optional: macOS Background Service (`launchd`)

To keep ZeroG running automatically in the background even after closing your terminal or Antigravity, create `~/Library/LaunchAgents/com.zerog.mobile.plist` and replace `/path/to/ZeroG` with your local clone path:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.zerog.mobile</string>
  <key>ProgramArguments</key>
  <array>
    <string>/path/to/ZeroG/start.sh</string>
  </array>
  <key>WorkingDirectory</key>
  <string>/path/to/ZeroG</string>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>3</integer>
  <key>StandardOutPath</key>
  <string>/tmp/zerog.log</string>
  <key>StandardErrorPath</key>
  <string>/tmp/zerog.log</string>
</dict>
</plist>
```

```bash
# Load and start the service
launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/com.zerog.mobile.plist

# Restart after rebuilding
launchctl kickstart -k "gui/$(id -u)/com.zerog.mobile"

# Stop and unload the service
launchctl bootout "gui/$(id -u)" ~/Library/LaunchAgents/com.zerog.mobile.plist

# Follow live logs
tail -f /tmp/zerog.log
```

---

## Security Architecture

ZeroG is built as a single-user, localhost-first personal remote interface:

* **Strict `127.0.0.1` Binding:** The HTTP server binds exclusively to `127.0.0.1:3847` (never `0.0.0.0`).
* **Host / Origin / CSRF Middleware:** Validates incoming `Host` headers (`127.0.0.1`, `localhost`, `*.ts.net`) to block DNS rebinding, and rejects cross-site `Origin` / `Sec-Fetch-Site` requests on mutating endpoints.
* **Private WireGuard Transport:** Remote access is restricted to authenticated devices on your Tailnet via Tailscale Serve (with Funnel disabled).
* **Path Containment:**
  * `/api/files`, `/api/file`, `/api/project-media`, `/api/git/*`, and `/api/terminal/*` are confined to `ZEROG_PROJECTS_DIR` (default `~/projects/apps/`) with symlink resolution checks; traversal attempts return `403`.
  * `/api/media` only serves validated files under `~/.gemini/antigravity`, `~/.gemini/antigravity-cli`, and `~/projects`.
* **`/api/media` Sandbox CSP:** Serves media and local artifacts with strict sandbox `Content-Security-Policy` headers to prevent inline script execution and XSS.
* **No Permission Bypass:** ZeroG never passes `--dangerously-skip-permissions` to `agy`.

For the full threat model and vulnerability disclosure process, see [`SECURITY.md`](./SECURITY.md).

---

## Platform Support

* **macOS:** Full support (pure stdlib PTY terminal, built-in `sips` HEIC→JPEG conversion, `launchd` background service, Tailscale Serve).
* **Linux:** Compatible (automatic `$SHELL`/`bash`/`sh` detection, pipe-based interactive terminal; run via `systemd` or `./start_zerog.sh`).
* **Windows:** Not supported natively (relies on Unix process-group syscalls); runs under **WSL2** like Linux.

---

## Project Structure

```text
ZeroG/
├── main.go              # HTTP server, security middleware, routing, and static asset serving
├── config.go            # Port, .env loading, and dynamic path configuration
├── .env.example         # Optional environment variables template
├── LICENSE              # PolyForm Noncommercial License 1.0.0
├── SECURITY.md          # Security policy, reporting process, and threat model
├── CODE_OF_CONDUCT.md   # Contributor Covenant v2.1
├── CONTRIBUTING.md      # Contribution and development guide
├── security_test.go     # Host/Origin/CSRF, XSS, SSRF, and path-containment security tests
├── db.go                # Read-only conversation_summaries.db queries and ~/projects/apps management
├── db_test.go           # Sidebar chat filtering and custom title unit tests
├── transcript.go        # transcript.jsonl parsing, pagination, and artifact extraction
├── agy.go               # Detached ChatJob runner, media budget guard, and chat matching
├── acp.go               # agy acp (Agent Client Protocol) JSON-RPC 2.0 desktop sync client
├── acp_test.go          # ACP streaming, permission approval, and parsing unit tests
├── media.go             # HTTP Range media/video streaming, sandbox CSP, and path validation
├── upload.go            # Image/file upload (up to 25 MB) and macOS HEIC→JPEG conversion
├── upload_test.go       # Media budget guard unit tests
├── git.go               # Git status and unified diff endpoints
├── files.go             # Project directory browser, file reader, and project media scanner
├── terminal.go          # Detached, reconnectable interactive SSE terminal
├── terminal_test.go     # Interactive PTY and disconnect-resilience unit tests
├── pty_darwin.go        # Pure Go stdlib macOS PTY allocation
├── pty_other.go         # Non-macOS pipe fallback
├── watch.go             # Live Tail SSE watcher for desktop sessions
├── push.go              # Pure Go stdlib VAPID + RFC 8291 Web Push
├── usage.go             # Token usage statistics and rate-limit tracking
├── start_zerog.sh       # Background service manager (start/stop/restart/rebuild/status/logs)
├── start.sh             # Foreground startup script
└── public/
    ├── index.html       # ZeroG mobile PWA shell
    ├── styles.css       # Dark theme, iPhone safe-area, and mobile keyboard layout
    ├── i18n.js          # Bilingual UI strings (English & Turkish) and language switcher
    ├── app.js           # Client state, Markdown rendering, job polling, right panel, and modals
    ├── sw.js            # PWA Service Worker (Web Push & notification deep-links)
    ├── manifest.webmanifest
    └── icon.svg
```

---

## Known Notes

* **Mac Sleep Mode:** If your Mac goes to sleep while you are away, remote access will pause until it wakes. Disable automatic sleep on power adapter or run `caffeinate -s`.
* **Video Formats:** iPhone Safari plays `.mp4` (H.264/HEVC) and `.mov` videos natively with the best reliability.
* **Desktop Sync Refresh:** ZeroG writes mobile messages directly into Antigravity Desktop sessions via `agy acp --app-data-dir antigravity`, while chronologically merging legacy `antigravity-cli` linked chats. Because Antigravity Desktop caches the currently open chat in RAM, simply switch to another chat and back (or refresh the window) to view newly sent mobile messages on desktop.
* **Zero Idle Quota Usage:** ZeroG makes zero AI model requests while idle in the background; quota is only consumed when you explicitly send a message.

---

## Sponsor

If ZeroG is useful to you and you would like to support its development:

[![Sponsor](https://img.shields.io/badge/Sponsor-%E2%9D%A4-ea4aaa?style=for-the-badge&logo=github-sponsors)](https://github.com/sponsors/tuncayka)

---

## License

This project is licensed under the **PolyForm Noncommercial License 1.0.0**. Personal and noncommercial use is free; commercial use or offering ZeroG as a paid product or service requires permission. See [`LICENSE`](./LICENSE) for full details.
