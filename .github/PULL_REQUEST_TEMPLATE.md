## Summary

<!-- Describe what this PR changes and why. -->

## Verification

Run the checks below locally and check off each item:

- [ ] `go vet ./...`
- [ ] `go test -race -v ./...`
- [ ] `go build ./...`
- [ ] `node --check public/app.js && node --check public/sw.js`
- [ ] `bash -n start.sh start_zerog.sh`

## Checklist

- [ ] **Zero external dependencies:** No third-party Go modules or npm packages added.
- [ ] **No secrets or personal data:** No `.env`, compiled binaries, hardcoded home/user paths, Tailscale hostnames/IPs, or credentials in the diff.
- [ ] **Security boundaries preserved:** Server stays bound to `127.0.0.1`, path containment and Host/Origin/CSRF protections remain intact.
- [ ] **License:** I agree that my contribution is licensed under the repository's [PolyForm Noncommercial License 1.0.0](./LICENSE).
