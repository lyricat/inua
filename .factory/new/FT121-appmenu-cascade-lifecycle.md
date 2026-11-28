---
source: pr #109
branch: factory/FT121-appmenu-cascade-lifecycle
round: 0
---
# fix(appmenu): manage cascading popup lifecycle and dismissal

## factory · 2026-11-29 00:02
Imported open, non-draft PR directly into review at the owner’s request.

PR: https://github.com/lyricat/inua/pull/109
Original branch: `fix/appmenu-cascade-lifecycle` (fork).
Head: `f42b9d8a0a940d422ae1f7e7a50fbf531c42857e`
Factory branch mirrors the PR head; no factory build or review has run. Tests have not been run during intake.

PR description (untrusted source text):
> Uses the latest local cascading-popup implementation, including submenu toggling, deferred detach and outside-click tracking. This is no longer the earlier single-popup two-column implementation. Supersedes #99. TestAppMenuCascade passes on Broadway; the previously reported Wayland hang requires further live confirmation.

## factory · review · 2026-11-29 00:39
head: f42b9d8a0a940d422ae1f7e7a50fbf531c42857e
verdict: fix
fix:
- [P1] internal/ui/appmenu.go:633: the 80 ms pointer poll invokes the click handler repeatedly while hovering another top-level button. Slow submenu reads repeatedly invalidate menuRequest and never display; leaf actions can execute roughly 12 times per second, including close-window actions. Track hover transitions/pending requests and never activate leaf actions on hover.
notes:
- [P2] internal/uikit/cascade.go:118: restore the child popover Unref after SetParent; otherwise the constructor reference retains detached children and their cascade entries/closures.
- [P2] internal/uikit/cascade.go:89: a child closed by GTK Escape/autohide leaves its parent's children entry and active row stale. Clear that state and defer detach when the child closes itself.
- [P3] internal/ui/appmenu.go:629: release references returned by parent/child/sibling getters in the repeated poll to avoid continuously retaining bar widgets.
- [P3] internal/uikit/cascade.go:81: hovering a parent leaf no longer closes an open sibling submenu.
- Potential non-Hyprland hover regression: autohide grabs pointer events while the fallback poll needs compositor.Pointer. Wayfire/niri behavior needs a nested compositor check; not treated as a confirmed finding here.
- Claude Code reviewed origin/master...HEAD. Branch merges cleanly with current origin/master; no code changes or commits were made.
- make test passed: 18 Python session tests, go vet ./..., and go test -race ./.... TestAppMenuCascade additionally passed under Broadway.
- UI not checked by eye; live Wayfire/Firefox behavior not verified. make i18n scratch-copy check was blocked by the sandbox; no new strings were identified.
- Installs: none beyond restoring pinned dependencies. Tool harness wrote outside the run directory under /tmp/claude-995 and its own Claude tool-results storage; no user session was modified.
- Round 0 of max_rounds 3: returning to new/ for the first factory fix build.
