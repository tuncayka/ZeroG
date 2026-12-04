# Contributing to ZeroG

Thank you for your interest in contributing to **ZeroG**!

## Code of Conduct

All contributors are expected to follow our [Code of Conduct](./CODE_OF_CONDUCT.md).

## Design Principles

- **Zero external dependencies:** The backend uses only the Go standard library (`go.mod` has no third-party modules) and the frontend uses vanilla HTML, CSS, and JavaScript. Please keep it dependency-free.
- **Privacy & Localhost-first security:** Never introduce hardcoded user paths, hostnames, credentials, or external telemetry. Keep the server bound strictly to `127.0.0.1`.

## Local Development

1. Fork the repository and clone your fork.
2. Optionally copy `.env.example` to `.env` to customize local paths or port (never commit `.env`).
3. Make your changes and run the verification checks before opening a Pull Request:

```bash
go vet ./...
go test -v ./...
go build -o antigravity-mobile .
node --check public/app.js
bash -n start_zerog.sh
```

## Opening a Pull Request

- Keep PRs focused on a single feature or bug fix.
- Describe what changed, why it is needed, and how you tested it.
- Ensure all tests pass and no personal data or build artifacts are included in your diff.

## License

By contributing to ZeroG, you agree that your contributions will be licensed under the repository's [PolyForm Noncommercial License 1.0.0](./LICENSE).
