# Upgrade Go toolchain past vulnerable crypto/x509 (eMudhra)

## lyric · 2026-12-31 23:17
From pwn.watch dependency scan (feed updatedAt 2026-12-31T07:24:32Z, go/rust/npm, live+closed); scanned commit lyricat/inua @ 175c91b.

[P0] Toolchain go@1.26.0 (root go.mod) — eMudhra intermediate CA private-key compromise, live/supply-chain/critical, CVE-2026-111943. Go versions <1.26.10 do not intercept certificates from the compromised intermediate in crypto/x509. The release workflow uses stable and is unaffected, but CI uses `go-version-file: go.mod` and local builds can use an unfixed compiler.
Fix: raise the root go.mod / toolchain to Go >=1.26.10 / 1.27.3+ (pin it in go.mod), and rebuild/redeploy with the fixed toolchain.
https://pwn.watch/i/emudhra-intermediate-ca-compromise

[P0, conditional] go@1.24.0 (third_party/puregotk) and go@1.18 (third_party/go-imap) — same eMudhra event. When replaced into the root module, the root toolchain governs; they only take effect when built standalone in those subdirectories. Fixing the root module covers the main binary; decide explicitly whether to also raise these go.mod directives or document why they stay, and do not silently leave a standalone-buildable vulnerable module undocumented.

Acceptance:
- Root go.mod (and toolchain line, if present) requires a fixed Go version >=1.26.10 / 1.27.3+; `go version` used in CI from go-version-file is therefore fixed.
- Explicit, recorded decision for third_party/puregotk and third_party/go-imap go directives.
- `make test` (factory.toml test command) passes; no .github/workflows/ changes.
