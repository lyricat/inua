---
source: pr #112
branch: factory/FT123-files-grouping-controls
round: 0
---
# feat(files): add grouping controls

## factory · 2026-12-06 00:02
Imported open, non-draft PR directly into review at the owner's request.

PR: https://github.com/lyricat/inua/pull/112
Original branch: `feat/files-grouping-controls` (fork).
Head: `5520144f9faf1034a3107ed94711a3305bd8d7c9`
Factory branch mirrors the PR head; no factory build or review has run. Tests have not been run during intake.

PR description (untrusted source text):
> Adds visible controls for the existing per-folder grouping feature.
>
> - Add a **View → Group by** submenu for type, modification date, size, and no grouping.
> - Add a stacked-icon toolbar toggle beside the view selector. Its active state uses the accent color; toggling grouping off preserves the last selected mode per folder.
> - Keep existing grouping preferences working and remember the last mode separately when grouping is disabled.
> - Update the Files help and translations.
>
> Verification:
>
> - `make generate`
> - `make i18n`
> - `go test ./internal/apps/files -run '^TestGroupByValidation$'`
> - `PUREGOTK_LIB_FOLDER=… go test ./internal/filesui -run '^(TestModifiedGroupOrder|TestSizeGroupBoundaries|TestGroupedSortKeepsFoldersAndSectionOrder|TestGridSectionsStartOnSeparateRows|TestGroupedTypeSortsSameExtensionsTogether)$'`
> - `CGO_ENABLED=0 go build -o bin/inua-files ./cmd/inua-files`
> - Manually checked the Files window on NixOS: the View menu is present, the stacked toggle is active, and the Home folder shows a `Folders · 41` section.
>
> A broad package test run in the local environment is affected by existing system Trash entries under `/storage` and `/mnt`; the GTK UI test package also needs `PUREGOTK_LIB_FOLDER`. The focused grouping tests pass.

## factory · review · 2026-12-06 00:09
head: 5520144f9faf1034a3107ed94711a3305bd8d7c9
verdict: pass
notes:
- [P2] internal/filesui/pane.go:963: the toolbar toggle is insensitive in the columns view, where grouping still applies; View → Group by and the context menu still change grouping there. Fix: SetSensitive(p.mode == inFolder), and restore "columns" in docs/files.md:90-91.
- [P3] internal/filesui/pane.go:964: with grouping off the tooltip always says "Group by type", but the click applies LastGroupBy. Derive the tooltip from the mode the click will apply.

## factory · 2026-12-06 07:34
Merged into `master` at `64555f00` (merge of `5520144f`). Tagged: `v0.1.45`.
PR #112 was already closed/merged by the push; no close comment needed.
Branch `factory/FT123-files-grouping-controls` kept (ship actions: merge, tag, push).
