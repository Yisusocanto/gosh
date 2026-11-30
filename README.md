# ◆ gosh

[![Release](https://img.shields.io/github/v/release/Yisusocanto/gosh?style=flat-square&color=8B7CF6)](https://github.com/Yisusocanto/gosh/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-34D399?style=flat-square)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27+-38BDF8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)

**gosh** is a fast, modern, keyboard-driven Terminal UI (TUI) for managing Docker & Docker Compose deployments on remote VPS servers over SSH — without memorizing long commands or juggling multiple SSH sessions.

Built in Go with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea), [Lip Gloss v2](https://github.com/charmbracelet/lipgloss), and `golang.org/x/crypto/ssh`.

<p align="center">
  <img src="./docs/demo.gif" alt="gosh TUI interactive demo" width="880" />
</p>

---

## Screenshots

| Docker Compose & Services Dashboard | Live Streaming Log Viewer |
| :---: | :---: |
| ![Services Dashboard](./docs/services.png) | ![Live Logs](./docs/logs.png) |

<p align="center">
  <img src="./docs/system.png" alt="VPS Health and Docker Resource Stats" width="760" />
</p>

---

## Features

- **Multi-Server Profile Manager** — Save, edit, delete, and switch between multiple VPS servers directly inside the TUI (persisted cleanly in YAML).
- **Smart Project Discovery (`p`)** — Automatically detects active Compose stacks (`docker compose ls`) and scans your VPS for Compose files (including custom names like `docker-compose.prod.yml` inside `deploy/` folders).
- **Complete Docker Compose Control**:
  - Live table of services with color-coded status pills (`● RUNNING`, `○ EXITED`, `◌ DOWN`, `↻ RESTART`, `● UNHEALTHY`), images, uptime, and ports.
  - Toggle between **Compose Project Services** and **All VPS Containers** (`a`).
  - Manage **individual services**: start (`u`), stop (`s`), restart (`r`), or jump straight to logs (`l` / `Enter`).
  - Manage the **entire stack**: up all (`U`), stop all (`S`), restart all (`R`), bring stack down (`D`), pull (`P`), or rebuild & up (`B`) — with confirmation dialogs for destructive actions.
  - Even when a stack is `down`, defined services remain visible so you can start any single service on demand.
- **Real-Time Streaming Log Viewer** — Inspect the last 200 lines or toggle live-streaming follow mode (`f` / `docker compose logs -f`) for a single service or all services, with error/warning highlighting.
- **VPS Health & Docker Resource Monitor** — Hostname, OS, uptime, CPU load, visual RAM & disk progress bars, Docker version, and live `docker stats` per container.
- **Quick Remote Console** — Execute one-off commands (`git status`, `git pull`, `ls -la`, etc.) automatically inside your active project directory with command history.
- **Secure SSH Authentication** — Supports local `ssh-agent` (Linux, macOS, and Windows OpenSSH named pipe) and private key files, plus strict `~/.ssh/known_hosts` verification by default.

---

## Installation

### Option 1: Install with Go (Recommended)

```bash
go install github.com/Yisusocanto/gosh@latest
```

Make sure your Go binary folder (`$(go env GOPATH)/bin`, usually `~/go/bin`) is in your `PATH`.

### Option 2: Download Prebuilt Binary (No Go Required)

Download the latest archive for **Linux**, **macOS**, or **Windows** from the [GitHub Releases](https://github.com/Yisusocanto/gosh/releases) page, extract it, and place the `gosh` binary somewhere in your `PATH`.

### Option 3: Build from Source

```bash
git clone https://github.com/Yisusocanto/gosh.git
cd gosh
go build -o gosh .
```

### Updating `gosh`

```bash
go install github.com/Yisusocanto/gosh@latest
```

Check your installed version anytime with `gosh --version`.

---

## Quick Start

### 1. Interactive Setup

Just run:

```bash
gosh
```

On first launch, press `n` (or `Enter`) to add your VPS profile:
- **Profile Name** — e.g. `production`
- **Host / IP[:port]** — e.g. `203.0.113.10` (port `22` is used if omitted)
- **SSH Username** — e.g. `ubuntu` or `azureuser`
- **Private Key** — filename inside `~/.ssh/` (e.g. `id_ed25519`), full path, or blank to use `ssh-agent`
- **Remote Project Directory** — e.g. `~/my-app/deploy` or `/srv/app`
- **Compose File** *(optional)* — e.g. `docker-compose.prod.yml` (auto-detected if left blank)

### 2. Configuration File (Optional)

Profiles are saved automatically to:
- **Linux / macOS:** `~/.config/gosh/config.yaml`
- **Windows:** `%AppData%\gosh\config.yaml`

You can also copy [`config.example.yaml`](./config.example.yaml) and edit it manually.

### 3. CLI Flags

```bash
# Connect directly to a saved profile
gosh -s production

# Connect directly and override the project folder
gosh -s production --dir ~/other-project/deploy

# One-off connection without saving a profile
gosh --host 203.0.113.10 --user ubuntu --key id_ed25519 --dir /srv/my-app

# Use a custom config file
gosh --config ./servers.yaml

# Print version
gosh --version
```

> **SSH Host Key Verification:** By default, `gosh` verifies the server fingerprint against `~/.ssh/known_hosts`. If you haven't connected to the VPS before, run `ssh <user>@<host>` once to trust it (or pass `--insecure-host-key` for temporary testing).

---

## Keyboard Shortcuts

### Global (Workspace)
| Key | Action |
|---|---|
| `1` – `4` / `Tab` | Switch tabs (`Services`, `Logs`, `System`, `Console`) |
| `p` | Change or auto-discover remote Compose project / file |
| `x` | Disconnect and return to server selector |
| `?` | Open keyboard shortcuts help overlay |
| `q` / `Ctrl+C` | Quit cleanly |

### Services Tab
| Key | Action |
|---|---|
| `↑` / `↓` or `j` / `k` | Select service / container |
| `u` / `s` / `r` | Start / Stop / Restart **selected** service |
| `l` or `Enter` | Open logs for selected service |
| `U` / `S` / `R` | Up all / Stop all / Restart all Compose services |
| `D` | Bring stack down (`docker compose down`) |
| `B` / `P` | Rebuild & up (`up -d --build`) / Pull latest images |
| `a` | Toggle between Compose Project and All VPS Containers |
| `f` | Refresh immediately |

### Logs Tab
| Key | Action |
|---|---|
| `f` | Toggle live streaming follow mode (`-f`) |
| `a` | Toggle selected service vs. all Compose services |
| `r` | Reload last 200 lines |
| `g` / `G` | Jump to top / bottom |
| `c` | Clear log buffer |

---

## Architecture

```text
gosh/
├── main.go                     # CLI flags, signal handling, composition root
├── internal/
│   ├── config/                 # Multi-server YAML config, validation, migration
│   ├── sshclient/              # Encapsulated SSH transport, keep-alive, agent auth, streaming
│   ├── docker/                 # Safe Docker/Compose command builder + JSON/metrics parsers
│   └── tui/                    # Bubble Tea v2 UI (model, update, view, commands, messages, theme)
├── .github/workflows/          # Automated CI tests & cross-platform GitHub Releases
├── config.example.yaml         # Sample configuration
└── LICENSE                     # MIT License
```

---

## Development

```bash
# Run tests
go test -v ./...

# Static analysis
go vet ./...

# Build locally
go build -o gosh .
```

## License

Licensed under the [MIT License](./LICENSE).
