<div align="center">

<img src="docs/icon.svg" alt="AI Limit icon" width="84"/>

# AI Limit

**A native macOS menu bar app for tracking your AI coding quotas and balances in one glance.**

Monitor Claude, Codex, DeepSeek, Grok Build, and Google Antigravity with macOS 26 Liquid Glass vibrancy — pure Go, zero webview, zero cgo, zero telemetry.

[![CI](https://github.com/hoanglong2311/AI-limit/actions/workflows/ci.yml/badge.svg)](https://github.com/hoanglong2311/AI-limit/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/hoanglong2311/AI-limit)](https://github.com/hoanglong2311/AI-limit/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Platform](https://img.shields.io/badge/macOS-13%2B-000000?logo=apple&logoColor=white)](#requirements)
[![License](https://img.shields.io/github/license/hoanglong2311/AI-limit)](LICENSE)
[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/ai-limit)

**English** · [Tiếng Việt](README.vi.md)

<br/>

<img src="docs/screenshot.png" alt="AI Limit macOS menu bar preview" width="340"/>

</div>

---

## Supported Services

| Service | Metrics | Data Source | Refresh Policy |
| :--- | :--- | :--- | :--- |
| **Claude** | 5-hour & weekly quota + reset countdown | Read-only OAuth token from macOS Keychain (`Claude Code-credentials`) | Periodic (`>= 5m`), never refreshes token |
| **Codex** | 5-hour & weekly quota + reset countdown | Local session logs (`~/.codex/sessions/**/rollout-*.jsonl`), offline | Periodic (local file read only) |
| **DeepSeek** | Account balance (USD / CNY) | `GET https://api.deepseek.com/user/balance` (API key stored in Keychain) | Periodic |
| **Grok Build** | Weekly credit usage + period reset | Read-only `~/.grok/auth.json` (`web_login`/`oidc`) | Periodic (`>= 5m`), never refreshes token |
| **Antigravity** | Gemini (`5h`, `weekly`) & Claude/GPT (`5h`, `weekly`) | Official unmodified CLI (`agy usage --json`) | **On-demand only** (popover open / Refresh, `5m` cooldown) |

## Features

- **Native macOS UI (macOS 26 Liquid Glass)** — built with [MyGo](https://github.com/egoist/mygo) (`VibrancyGlass`, adaptive Light/Dark glass cards, automatic fallback on macOS 13–15 and Reduce Transparency).
- **Isolated per-provider scheduler** — every provider runs in its own goroutine with timeout and panic recovery; stale or expired data is never disguised as current.
- **Color-coded usage bars** — green (`< 50%`), yellow (`50–80%`), red (`> 80%`) with human-readable reset countdowns.
- **Per-service toggles** — enable or disable any service from **Settings**; disabled services are hidden and never polled.
- **Verified in-app updates** — checks GitHub Releases (no token), verifies SHA-256 checksums and `codesign`, swaps the bundle safely with automatic rollback.
- **Privacy & security first** — zero telemetry; secrets live only in macOS Keychain; never logs tokens or modifies other tools' OAuth sessions.

## Requirements

- **macOS 13+** (Apple Silicon or Intel, universal binary)
- **Go 1.27.3+** only if building from source (`brew install go`)

## Installation

### Option 1 — Homebrew (recommended)

```sh
brew install --cask hoanglong2311/tap/ai-limit
```

Installs `AI-limit.app` into `/Applications` and clears the quarantine attribute automatically.

To upgrade later:

```sh
brew upgrade --cask hoanglong2311/tap/ai-limit
```

### Option 2 — Prebuilt DMG (no Homebrew required)

1. Download `AI-limit-<version>-universal.dmg` from [Releases](https://github.com/hoanglong2311/AI-limit/releases).
2. Open the `.dmg` and drag `AI-limit.app` into `Applications`.
3. Because the app is ad-hoc signed (no Apple Developer ID), macOS blocks the first launch. Either:
   - Run `xattr -dr com.apple.quarantine /Applications/AI-limit.app`, or
   - Open `AI-limit` once → **System Settings > Privacy & Security** → click **Open Anyway**.
4. Optional checksum verification:
   ```sh
   shasum -a 256 AI-limit-*.dmg
   ```

### Option 3 — Build from source

```sh
git clone https://github.com/hoanglong2311/AI-limit.git
cd AI-limit
go run ./cmd/ai-limit
```

To package a universal `.app` and `.dmg`:

```sh
./scripts/package-macos.sh   # -> dist/AI-limit-<version>-universal.dmg
```

## Configuration

Settings (no secrets) are stored at `~/Library/Application Support/AI-limit/config.json`:

```json
{
  "claude_email": "",
  "codex_label": "ChatGPT",
  "interval": "5m",
  "demo": false,
  "services": {
    "claude": true,
    "codex": true,
    "deepseek": true,
    "grok": true,
    "antigravity": true
  }
}
```

- `claude_email`: leave empty to auto-detect from `~/.claude.json` or the profile endpoint.
- `codex_label`: account label shown on the Codex block.
- `interval`: Go duration string (`5m`, `10m`, minimum `1m`; Claude/Grok enforce `>= 5m`).
- `demo`: set `true` to show mock providers.
- CLI flags (`-interval`, `-claude-email`, `-codex-label`, `-demo`) override the file when launched from a terminal.

## Security & Provider Compliance

- **DeepSeek:** enter your API key in **Settings** → saved directly to macOS Keychain (`ai-limit.deepseek`, account `default`) via native `Security.framework` (`purego`, no cgo).
- **Claude & Grok Build:** read-only access to existing local logins; AI Limit never calls refresh endpoints or writes credentials.
- **Codex:** reads local JSONL session logs only (`~/.codex/auth.json` is never opened).
- **Antigravity:** invokes the official unmodified `agy usage --json` CLI strictly on demand (when opening the popover or clicking **Refresh**, with a 5-minute cooldown) and never reads Antigravity OAuth tokens directly.

See [SECURITY.md](SECURITY.md) for reporting vulnerabilities.

## Development

```sh
go vet ./...
go test -race ./...
go run ./cmd/ai-limit -demo=true
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for contribution guidelines and [CHANGELOG.md](CHANGELOG.md) for release history.

## License

[MIT](LICENSE) © 2026 hoanglong2311
