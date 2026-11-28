---
source: pr #108
branch: factory/FT120-overview-apps-pages
round: 0
---
# feat(overview): paginated app browsing and compact workspace mode

## factory · 2026-11-29 00:02
Imported open, non-draft PR directly into review at the owner’s request.

PR: https://github.com/lyricat/inua/pull/108
Original branch: `feat/overview-apps-pages` (fork).
Head: `8f5d8ebf5a60d8b6b50ef94f8bc4d05b2c024e2b`
Factory branch mirrors the PR head; no factory build or review has run. Tests have not been run during intake.

PR description (untrusted source text):
> ## Summary
> 
> This PR contains only the latest Overview changes, split into three focused commits:
> 
> 1. **Paginated apps and compact mode** — full Overview puts installed applications below workspace previews; Super+Tab keeps a compact workspace chooser. Application pages support scroll/dot navigation, click-to-launch and search. `inua call overview open compact` opens the compact mode explicitly.
> 2. **App-to-workspace drops** — launch an application after focusing an existing or new workspace. Dock payloads use the same tagged application format while preserving Dock reordering. Window placement remains subject to application reuse and compositor rules.
> 3. **Visual presentation** — smaller search field, workspace emphasis and page indicators, with full/compact screenshots. Removes an unsupported GTK CSS `max-width` declaration found during verification.
> 
> Based directly on upstream master `88a99286`. Does not include the fork's global-menu fixes, title-border preference, or the unrelated launcher icon helper change.
> 
> ## Verification
> 
> - `make i18n` (regenerated for the Go commit slices)
> - `CGO_ENABLED=0 go build ./cmd/inua-shell`
> - `go test ./internal/ui ./internal/shell` with the GTK library environment
> - Throwaway GTK/Xvfb scenario exercised full and compact rendering, application page changes, search hiding/restoring the application grid, and the app drop launch path. The fixture compositor recorded output/workspace focus and a real harmless command wrote its launch marker. The fixture is not committed.
> 
> The launch-path check invokes the drop routing directly; physical cross-monitor drag-and-drop and placement of already-running single-instance applications were not exercised. Live preview capture is unchanged. The isolated fixture emitted an application-startup warning and an unavailable XCompose-path warning; screenshots and the scenario still completed.
> 
> ## Screenshots
> 
> ### Full Overview
> 
> ![Full Overview with application pages](https://raw.githubusercontent.com/iamcheyan/inua/79ca7ae18779db542326efb97c4334265eea4157/docs/evidence/overview-app-pages/full.png)
> 
> ### Compact workspace chooser
> 
> ![Compact Overview](https://raw.githubusercontent.com/iamcheyan/inua/79ca7ae18779db542326efb97c4334265eea4157/docs/evidence/overview-app-pages/compact.png)


## factory · review · 2026-11-29 00:33
head: 8f5d8ebf5a60d8b6b50ef94f8bc4d05b2c024e2b
verdict: pass
notes:
- [P2] internal/ui/dock.go:502: tagged dock payloads break Apps widget drops. The widget still passes the full payload to ByID at internal/ui/widgets.go:182-184. Example: dragging firefox now looks up app:firefox instead of firefox and rejects the drop. Strip the app: tag in the widget handler while preserving its plain-ID tile payloads.
- [P3] internal/ui/shell.go:1132: sample niri and Wayfire Super+Tab bindings call overview toggle, which now opens the full app grid rather than the compact workspace chooser. Example: Mod+Tab using config/niri/config.kdl opens full mode. Provide compact toggle support and update these bindings.
- [P3] ui/style.css:2496: max-width is unsupported by GTK CSS. Parsing with GTK 4.22 reports No property named max-width; master parses without this error. Remove it and use a supported layout constraint if needed.

Scope: origin/master...HEAD, base 88a99286c7e0b783f8a84bc7d5cce943775f785f; reviewed by Claude Code. Branch merges cleanly with base. No P0/P1 findings; factory policy permits ready/ with the above non-blocking findings.
Validation: make test passed (exit 0): 18 session-script tests, go vet ./..., and go test -race ./... (117 packages passed, 32 without tests). Tests used throwaway HOME and XDG/cache directories. Translation extraction in a scratch copy matched committed catalogs. No installs requiring reporting; no tracked files changed during review.
Not checked: UI not checked by eye; no nested compositor or physical cross-monitor drag-and-drop exercised. Launch-after-drop was traced, not exercised; compositor/app reuse controls final placement.

## factory · 2026-11-29 07:32
Shipped ready/ → done/ at the owner’s request.
Merge commit: 915dfe3ea2873dfed2b09eb5eac4e6de2a942b40
Release tag: v0.1.44 (master d4e0e283e0803cba67f647295b7cdac4dc58241c).
Merged in order FT120, FT121, FT122; no additional inter-item dependencies identified and no conflicts. Reviewed branch heads were unchanged.
Verification: make test passed after each merge and again on combined master: 18 Python session tests, go vet ./..., CGO_ENABLED=1 go test -race ./...; final 118 packages passed, 31 without test files. make i18n ran after every merge; generated catalogs unchanged. No Blueprint layouts changed, so make generate was not required. Forbidden paths unchanged; worktree clean.
Publication: master and annotated tag pushed atomically and verified on origin. Initial credential-helper request lacked repository path; the single retry used per-command credential.useHttpPath=true and succeeded.
GitHub PR #108: already merged automatically by the master push; verified MERGED. No additional owner-linked issues identified. Branch retained: clean is not enabled in factory.toml (default merge, tag, push).
Installs: none. UI not checked by eye; existing review notes and unverified live input/compositor behaviour remain applicable. No running user session was modified.
