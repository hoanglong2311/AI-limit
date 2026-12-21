# Security Policy

## Reporting a Vulnerability

Please **do not** open public GitHub issues for security vulnerabilities (such as credential leaks, update verification bypasses, or Keychain handling bugs).

Instead, report them privately via [GitHub Security Advisories](https://github.com/hoanglong2311/AI-limit/security/advisories/new).

## Security Principles

- **No plaintext secrets in repo or config:** `config.json` stores only display preferences and service toggles. DeepSeek API keys are written directly to macOS Keychain via `Security.framework` (`SecItemAdd`/`SecItemUpdate`) without passing through CLI arguments or logs.
- **Read-only local credentials:** For Claude Code and Grok Build, AI Limit reads local credentials in read-only mode and never refreshes or modifies tokens.
- **Official CLI for Antigravity:** AI Limit invokes the unmodified `agy usage --json` CLI on demand and never reads Antigravity OAuth tokens directly.
- **Verified self-updates:** In-app updates allowlist GitHub HTTPS hosts only, verify SHA-256 checksums before mounting DMGs read-only, check bundle ID and version, and verify `codesign` before swapping the app bundle.
