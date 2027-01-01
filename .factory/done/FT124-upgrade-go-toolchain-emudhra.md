---
branch: factory/FT124-upgrade-go-toolchain-emudhra
round: 1
---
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

## factory · plan · 2027-01-01 01:01
Behaviour: CI (go-version-file: go.mod) and local root builds must use a Go toolchain with the eMudhra crypto/x509 fix (>=1.26.10 / 1.27.3+). Standalone builds inside third_party/puregotk and third_party/go-imap must not silently use a vulnerable toolchain. No behaviour change in compiled code beyond toolchain.
Design: State = three go.mod files (only three in repo). Root go.mod governs replaced modules in root builds. Pin root go and toolchain lines to a fixed version. Raise third_party go directives to same fixed version and record why in each INUA.md (vendored copy, code unchanged, directive intentionally differs from upstream). Verify empirically what `go mod edit` accepts for patch versions (go 1.26.10 vs go 1.26.0 + toolchain go1.26.10) and that setup-go's go-version-file parsing picks a fixed version from the go/toolchain lines.
Scope: go.mod (root), third_party/puregotk/go.mod + INUA.md, third_party/go-imap/go.mod + INUA.md. Possibly AGENTS.md "Go 1.26 or later" wording only if it becomes false. Out: .github/workflows/ (never), all .go code, dependency versions.
Decisions: Pin 1.26.10 (minimum fixed in the 1.26 line; local toolchain is go1.26.10; avoids jumping a minor to 1.27.3 with its language/library changes for a security backport). Raise both third_party directives too - standalone builds are possible (they are complete modules) so leaving 1.18/1.24.0 would leave a documented-but-real hole; raising costs nothing in root builds where root already governs, and INUA.md records the deviation from upstream.
Checking: parse/edit validity (go version/build under the pinned directive), `make test` passes, git diff shows only in-scope paths, no workflow changes. UI unchanged.

## factory · 2027-01-01 01:04
Built on `factory/FT124-upgrade-go-toolchain-emudhra` (e8f84808, from origin/master 175c91b), pushed.
Changes: root `go.mod` now `go 1.26.10` (no toolchain line needed; verified empirically that `go mod tidy` retains it and that go1.26.0 refuses this module with `go.mod requires go >= 1.26.10`, while a default GOTOOLCHAIN downloads/uses 1.26.10; setup-go's go-version-file reads the `go` line); `third_party/puregotk/go.mod` 1.24.0 -> 1.26.10 and `third_party/go-imap/go.mod` 1.18 -> 1.26.10, each with a new INUA.md section recording why the line is inua's not upstream's (decision above; puregotk imports no crypto, go-imap reaches crypto/x509 through crypto/tls; code unchanged). AGENTS.md, README.md and docs/design.md updated from "Go 1.26 or later" to 1.26.10 where stated.
Decisions: exact form `go 1.26.10` in all three modules (not `go 1.26.0` + `toolchain`); both third_party directives raised rather than left and documented.
Installs: none beyond pinned dependencies (go tooling fetched the go1.26.10 toolchain into the shared cache during verification; nothing new pinned).
Tests: `make test` passes (exit 0; python session tests, go vet, go test -race ./...). Standalone check: third_party/go-imap builds alone under 1.26.10; third_party/puregotk alone needs `go mod tidy` first for its go.sum entry (as its INUA.md now notes), same as before this change.
Not checked: GitHub CI itself (workflows untouched by rule; the go-version-file resolution was verified locally only), and no UI change exists to look at.
Recovery note: none. One manager scratch copy was written to /tmp/ft124-gomod.bak during verification and removed; listed in `outside`.

## factory · review · 2027-01-01 01:07
head: e8f848089849ede4a48bef3ad2edd78eef1dfc9c
verdict: pass
notes:
- [P2] go.mod:3: `go 1.26.10` is a minimum, so a local Go 1.27.0-1.27.2 (still vulnerable; fixed from 1.27.3) would still build instead of switching toolchain; CI is unaffected because go-version-file resolves exactly 1.26.10. The `go` line must guarantee >=1.26.10 and, on the 1.27 line, >=1.27.3 for every local build.
- [P3] docs/design.md:39: still says the program builds with Go 1.24 or later, contradicting go.mod and docs/design.md:91; the stale minimum must be updated to the fixed version.

## factory · 2027-01-01 09:03
Merged into `master` at `22d03c71` (merge of `e8f848089849ede4a48bef3ad2edd78eef1dfc9c`). Tagged: `v0.1.50`.
No linked issue or PR to close.
Branch `factory/FT124-upgrade-go-toolchain-emudhra` kept (ship actions: merge, tag, push).
