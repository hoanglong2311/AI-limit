<div align="center">

<img src="docs/icon.svg" alt="AI Limit icon" width="84"/>

# AI Limit

**Ứng dụng menu bar macOS theo dõi hạn mức và số dư các dịch vụ AI tại một chỗ.**

Hỗ trợ Claude, Codex, DeepSeek, Grok Build và Google Antigravity với giao diện macOS 26 Liquid Glass — viết bằng Go thuần với [MyGo](https://github.com/egoist/mygo), không webview, không cgo, không telemetry.

[![CI](https://github.com/hoanglong2311/AI-limit/actions/workflows/ci.yml/badge.svg)](https://github.com/hoanglong2311/AI-limit/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/hoanglong2311/AI-limit)](https://github.com/hoanglong2311/AI-limit/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Platform](https://img.shields.io/badge/macOS-13%2B-000000?logo=apple&logoColor=white)](#yêu-cầu)
[![License](https://img.shields.io/github/license/hoanglong2311/AI-limit)](LICENSE)
[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/ai-limit)

[English](README.md) · **Tiếng Việt**

<br/>

<img src="docs/screenshot.png" alt="Giao diện AI Limit trên macOS menu bar" width="340"/>

</div>

---

## Dịch vụ hỗ trợ

| Dịch vụ | Thông số | Nguồn dữ liệu | Cơ chế làm mới |
| :--- | :--- | :--- | :--- |
| **Claude** | Hạn mức 5h & tuần + đếm ngược reset | Đọc OAuth token (chỉ đọc) từ Keychain (`Claude Code-credentials`) | Định kỳ (`>= 5m`), không bao giờ refresh token |
| **Codex** | Hạn mức 5h & tuần + đếm ngược reset | Đọc log phiên local (`~/.codex/sessions/**/rollout-*.jsonl`), không dùng mạng | Định kỳ (chỉ đọc file local) |
| **DeepSeek** | Số dư tài khoản (USD / CNY) | `GET https://api.deepseek.com/user/balance` (API key lưu trong Keychain) | Định kỳ |
| **Grok Build** | % credit kỳ hiện tại + đếm ngược reset | Đọc `~/.grok/auth.json` (`web_login`/`oidc`, chỉ đọc) | Định kỳ (`>= 5m`), không bao giờ refresh token |
| **Antigravity** | Gemini (`5h`, `tuần`) & Claude/GPT (`5h`, `tuần`) | Gọi CLI chính thức `agy usage --json` (không đọc OAuth token) | **Chỉ on-demand** (mở popover / bấm Làm mới, cooldown `5m`) |

## Yêu cầu

- **macOS 13+** (Apple Silicon hoặc Intel, bản universal)
- **Go 1.27.3+** nếu tự build từ source (`brew install go`)

## Cài đặt

### Cách 1 — Homebrew (khuyên dùng)

```sh
brew install --cask hoanglong2311/tap/ai-limit
```

Tự động cài `AI-limit.app` vào `/Applications` và gỡ thuộc tính quarantine.

Cập nhật bản mới:

```sh
brew upgrade --cask hoanglong2311/tap/ai-limit
```

### Cách 2 — Tải file DMG (không cần Homebrew)

1. Tải `AI-limit-<phiên bản>-universal.dmg` tại trang [Releases](https://github.com/hoanglong2311/AI-limit/releases).
2. Mở file `.dmg`, kéo `AI-limit.app` vào thư mục `Applications`, rồi tháo ổ đĩa.
3. Vì app ký ad-hoc (chưa có Developer ID), lần đầu mở macOS sẽ chặn:
   - Chạy `xattr -dr com.apple.quarantine /Applications/AI-limit.app`, hoặc
   - Mở `AI-limit` một lần → **System Settings > Privacy & Security** → bấm **Open Anyway**.
4. Kiểm tra checksum (tuỳ chọn): `shasum -a 256 AI-limit-*.dmg`.

**Tự cập nhật trong app:** app tự kiểm tra GitHub Releases khi mở, mỗi 3 giờ và khi bấm **Làm mới**. Khi có bản mới, nút "Cập nhật lên vX.Y.Z" tải dmg, xác minh SHA-256 + `codesign` + bundle ID trước khi thay thế an toàn (tự khôi phục bản cũ nếu lỗi).

### Cách 3 — Build từ source

```sh
git clone https://github.com/hoanglong2311/AI-limit.git
cd AI-limit
go run ./cmd/ai-limit
```

Đóng gói `.app` universal và `.dmg`:

```sh
./scripts/package-macos.sh   # -> dist/AI-limit-<version>-universal.dmg
```

## Cấu hình

App lưu cấu hình (không chứa secret) tại `~/Library/Application Support/AI-limit/config.json`:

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

- Có thể bật/tắt từng dịch vụ trực tiếp trong màn hình **Cài đặt**.
- Phím `Esc` để ẩn popover, `Cmd+Q` để thoát.

## Bảo mật & tuân thủ chính sách

- **DeepSeek:** nhập API key trong **Cài đặt** → lưu trực tiếp vào macOS Keychain (`ai-limit.deepseek`, account `default`) qua `Security.framework` (`purego`), không đi qua dòng lệnh hay log.
- **Claude & Grok Build:** chỉ đọc credential hiện có, không bao giờ gọi refresh token hay ghi đè phiên đăng nhập.
- **Codex:** chỉ đọc file log phiên local (`~/.codex/auth.json` không bao giờ được mở).
- **Antigravity:** gọi binary `agy` chính thức nguyên bản qua `agy usage --json` hoàn toàn on-demand (khi mở popover hoặc bấm **Làm mới**, cooldown 5 phút), tuyệt đối không đọc file OAuth token của Antigravity.

## Phát triển & kiểm thử

```sh
go vet ./...
go test -race ./...
```

Xem thêm [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md) và [CHANGELOG.md](CHANGELOG.md).

## Giấy phép

[MIT](LICENSE) © 2026 hoanglong2311
