# Changelog

## v0.1.9

### Tính năng mới
- **Antigravity quota tracking (on-demand):** hỗ trợ theo dõi hạn mức Google Antigravity qua CLI chính thức `agy usage --json` (không đọc OAuth token trực tiếp, không gọi API nội bộ).
  - Tách 2 block `Antigravity · Gemini` (`5h`, `tuần`) và `Antigravity · Claude/GPT` (`5h`, `tuần`), gom chung 1 nút bật/tắt trong Cài đặt.
  - Chỉ làm mới khi mở popover hoặc bấm **Làm mới** (không polling chạy nền), kèm cooldown 5 phút và fallback tìm binary `agy` khi mở từ Finder.
- **macOS 26 Liquid Glass UI:** nâng `github.com/egoist/mygo` lên `v1.0.0-beta.14` (reactive UI), bật nền kính mờ `VibrancyGlass` (`VibrancyTint` theo Light/Dark mode, bo góc 16px) cùng glass card cho từng dịch vụ.

### Thay đổi & yêu cầu hệ thống
- Yêu cầu tối thiểu **macOS 13.0** (theo yêu cầu của Go 1.27.3+ và MyGo v1.0.0-beta.14).
