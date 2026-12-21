# Contributing to AI Limit

Thanks for your interest in contributing to **AI Limit**!

## Development Setup

- **macOS 13+** (Apple Silicon or Intel)
- **Go 1.27.3+** (`brew install go` or `GOTOOLCHAIN=auto`)

```sh
git clone https://github.com/hoanglong2311/AI-limit.git
cd AI-limit
go test -race ./...
go run ./cmd/ai-limit
```

## Guidelines

1. **Fork & branch** from `main` (e.g. `feat/your-feature`, `fix/your-bug`).
2. **Keep credentials read-only & safe:**
   - Never refresh, rotate, or overwrite another tool's OAuth tokens.
   - Never log or display secrets, tokens, or user IDs in logs, errors, or UI.
   - Follow each provider's Terms of Service (e.g. invoke official CLI interfaces rather than extracting tokens where prohibited).
3. **Write tests** for any new provider, parser, scheduler behavior, or view logic.
4. **Verify before opening a PR:**
   ```sh
   go vet ./...
   go test -race ./...
   ```
5. Open a Pull Request linking the relevant issue (`Closes #<id>`).
