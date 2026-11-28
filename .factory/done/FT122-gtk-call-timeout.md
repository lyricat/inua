---
source: pr #111
branch: factory/FT122-gtk-call-timeout
round: 0
---
# fix(gtkx): skip queued callbacks after their caller times out

## factory · 2026-11-29 00:02
Imported open, non-draft PR directly into review at the owner’s request.

PR: https://github.com/lyricat/inua/pull/111
Original branch: `fix/gtk-call-timeout` (fork).
Head: `8d8a62339fdf937ea0447f4d208131fdb2073b23`
Factory branch mirrors the PR head; no factory build or review has run. Tests have not been run during intake.

PR description (untrusted source text):
> Skips a queued main-loop callback if its waiting caller has already timed out. Running callbacks cannot be interrupted. Prevents stale restart commands from executing after a stalled main loop recovers. TestCallDoesNotRunExpiredCallback passes.

## factory · review · 2026-11-29 00:54
head: 8d8a62339fdf937ea0447f4d208131fdb2073b23
verdict: pass
notes:
- Claude Code reviewed origin/master...HEAD, both changed files and all 14 gtkx.Call callers; no qualifying findings.
- make test passed: 18 Python session tests, go vet ./..., and CGO_ENABLED=1 go test -race ./... (118 packages passed).
- Targeted regression TestCallDoesNotRunExpiredCallback passed with the race detector.
- No installs. No code changes or commits made during review.
- Running callbacks remain non-interruptible as documented. No live stalled-main-loop reproduction or visual UI check performed.

## factory · 2026-11-29 07:32
Shipped ready/ → done/ at the owner’s request.
Merge commit: d4e0e283e0803cba67f647295b7cdac4dc58241c
Release tag: v0.1.44 (master d4e0e283e0803cba67f647295b7cdac4dc58241c).
Merged in order FT120, FT121, FT122; no additional inter-item dependencies identified and no conflicts. Reviewed branch heads were unchanged.
Verification: make test passed after each merge and again on combined master: 18 Python session tests, go vet ./..., CGO_ENABLED=1 go test -race ./...; final 118 packages passed, 31 without test files. make i18n ran after every merge; generated catalogs unchanged. No Blueprint layouts changed, so make generate was not required. Forbidden paths unchanged; worktree clean.
Publication: master and annotated tag pushed atomically and verified on origin. Initial credential-helper request lacked repository path; the single retry used per-command credential.useHttpPath=true and succeeded.
GitHub PR #111: already merged automatically by the master push; verified MERGED. No additional owner-linked issues identified. Branch retained: clean is not enabled in factory.toml (default merge, tag, push).
Installs: none. UI not checked by eye; existing review notes and unverified live input/compositor behaviour remain applicable. No running user session was modified.
