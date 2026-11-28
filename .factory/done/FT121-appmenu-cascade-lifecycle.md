---
source: pr #109
branch: factory/FT121-appmenu-cascade-lifecycle
round: 1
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

## factory · plan · 2026-11-29 01:30
Behaviour: hover switches eligible top-level submenus once per transition while a menu is open; pending slow reads are preserved. Leaf actions run only on click. Empty, invalid and disabled entries do nothing; close/rebuild resets tracking.
Scope: appmenu hover deduplication and related cascade lifecycle/ownership fixes from the review; no compositor capability redesign or unrelated changes.
Decisions: share eligibility and deduplication between GTK enter and pointer polling; never send hover through leaf activation, nor focus another window on hover. Release GTK getter references and defer submenu detach until after closed signals.
Checking: regressions for repeated hover during delayed reads, no leaf activation, child lifetime and self-close cleanup; make test; Broadway cascade tests; make i18n before Go commits. Live compositor UI requires separate manual checking.

## factory · 2026-11-29 01:30
Fix round 1 built and pushed at 8367836bd7433c968f13341e0052ac85fcb18543.
Commits: dd73f17f (cascade lifetime and sibling dismissal), 8367836b (hover-only submenu switching).
Fixed P1: repeated pointer polls no longer invoke clicks, repeat destructive leaf actions or invalidate slow submenu reads. GTK and polling share eligibility/deduplication; pending reads survive repeated hover. Also addressed constructor references, self-closed child state, leaf hover sibling dismissal and getter ownership from review notes.
Tests: make test passed independently on final HEAD (18 Python session tests, go vet ./..., go test -race ./...). Coder also ran Broadway TestAppMenuCascade and TestCascadeLifecycle, confirmed they were not skipped, and mutation-checked regressions. make i18n ran before each Go commit; catalogs unchanged. Branch already contains current origin/master; no merge needed. Worktree clean; no forbidden paths changed.
Verification setup: an initial manager test attempt used symlinked module files, rejected by go:embed; rerunning with real copied modules passed. This was a test environment error, not a code failure.
Installs: none. UI not checked by eye; live Hyprland, Wayfire, niri and Firefox and nested compositor behaviour remain unverified. GTK retains an extra root reference after focusable children in a plain-GTK probe too; tests do not assert root destruction.
Outside paths: coder tool-results storage under its own user configuration; no new top-level /tmp paths observed. No user session modified.
Moved new/ → review/ for review of round 1.

## factory · review · 2026-11-29 01:44
head: 8367836bd7433c968f13341e0052ac85fcb18543
verdict: pass
notes:
- [P3] internal/uikit/cascade.go:215: autohide on every cascade level lets GTK swallow the first press on another surface, including the parent bar. With File open, clicking a top-level Close entry dismisses File rather than activating Close until the second click; touch taps on parent leaves can likewise dismiss a child without activating the leaf. Consider parent-aware dismissal/input handling. Supported by GTK 4.22.4 check_autohide source; real input reproduction unavailable. The direct onAppMenuClicked test bypasses GTK event delivery.
- No P0/P1/P2 findings. Prior P1 hover repetition/leaf activation and four lifecycle/reference notes are fixed. Pending reads are deduplicated; leaf actions remain click-only.
- Claude Code reviewed origin/master...HEAD; branch merges cleanly with current origin/master. No code changes or commits; worktree clean.
- make test passed after correcting the review sandbox runtime directory: 18 Python session tests, go vet ./..., go test -race ./..., 117 packages passing. Initial failures in internal/hyprconf were caused by unset XDG_RUNTIME_DIR; rerun used a throwaway runtime directory. No remaining failing test.
- Broadway TestCascadeLifecycle, TestAppMenuCascade and TestAppMenuOpens passed without skips. Scratch clearAppMenu lifetime probe passed without GTK warnings. Scratch i18n extraction matched catalogs; gofmt clean; forbidden paths unchanged.
- UI not checked by eye. Real input/autohide behaviour, live Hyprland/Wayfire/niri/Firefox, pointer-poll coordinates with other layer reservations, and enter-event delivery without compositor.Pointer remain unverified.
- Installs: none; pinned modules restored into throwaway caches. Harness output outside run directory under its own temporary/tool-results storage; no new top-level temporary paths observed. No user session modified.
- Round 1 of max_rounds 3: moved review/ → ready/; not merged or shipped.

## factory · 2026-11-29 07:32
Shipped ready/ → done/ at the owner’s request.
Merge commit: ab5e7f3a3f26973973e69396026e43f728afd1f7
Release tag: v0.1.44 (master d4e0e283e0803cba67f647295b7cdac4dc58241c).
Merged in order FT120, FT121, FT122; no additional inter-item dependencies identified and no conflicts. Reviewed branch heads were unchanged.
Verification: make test passed after each merge and again on combined master: 18 Python session tests, go vet ./..., CGO_ENABLED=1 go test -race ./...; final 118 packages passed, 31 without test files. make i18n ran after every merge; generated catalogs unchanged. No Blueprint layouts changed, so make generate was not required. Forbidden paths unchanged; worktree clean.
Publication: master and annotated tag pushed atomically and verified on origin. Initial credential-helper request lacked repository path; the single retry used per-command credential.useHttpPath=true and succeeded.
GitHub PR #109: already merged automatically by the master push; verified MERGED. No additional owner-linked issues identified. Branch retained: clean is not enabled in factory.toml (default merge, tag, push).
Installs: none. UI not checked by eye; existing review notes and unverified live input/compositor behaviour remain applicable. No running user session was modified.
Verification environment: an initial merge command inside throwaway HOME could not find git identity and made no changes. Reissued using existing git identity, then all remaining verification passed.
