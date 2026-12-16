# Security Policy

## Supported Versions

Security fixes are applied to the latest `main` branch of ZeroG.

| Version | Supported |
| ------- | --------- |
| `main` (latest) | :white_check_mark: |
| Older commits | :x: |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub Issues or Pull Requests.**

If you discover a security vulnerability in ZeroG, please report it privately using **GitHub Security Advisories**:

- Report privately at: `https://github.com/tuncayka/ZeroG/security/advisories/new`

Please include:
- A clear description of the vulnerability and its potential impact.
- Steps to reproduce or a minimal proof-of-concept.
- Affected files, endpoints, or configurations.

We will acknowledge your report promptly, investigate, and coordinate a fix before public disclosure.

## Threat Model & Security Boundaries

ZeroG is designed as a **single-user, localhost-first personal remote interface** for Google Antigravity, including an interactive PTY terminal and workspace file access. Its security relies on the following boundaries:

1. **Strict `127.0.0.1` Binding:** ZeroG binds exclusively to `127.0.0.1` (never `0.0.0.0`). It is not designed to be exposed directly on a LAN or the public internet.
2. **Tailscale Funnel MUST Remain OFF:** Remote access is intended strictly over a private Tailscale Tailnet via `tailscale serve` (authenticated WireGuard devices only). Never enable **Tailscale Funnel** or expose ZeroG behind an unauthenticated public reverse proxy.
3. **Host, Origin & CSRF Protection:** Incoming requests are checked against allowed `Host` values (`127.0.0.1`, `localhost`, `*.ts.net`) to prevent DNS rebinding, and mutating API endpoints reject cross-site `Origin` / `Sec-Fetch-Site` requests and require expected content types to mitigate drive-by browser CSRF attacks.
4. **Path Containment & Workspace Isolation:** File browsing, Git operations, terminal execution, and chat workspaces are confined to the configured `ZEROG_PROJECTS_DIR` (with symlink resolution checks), and `/api/media` restricts access to allowed roots while defending against inline XSS and sensitive file exposure.
5. **No Permission Bypass:** ZeroG never passes `--dangerously-skip-permissions` to `agy` and uses zero third-party Go or npm dependencies to minimize supply-chain risk.
