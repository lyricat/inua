# Repository Guidelines

## Project Structure

inua is a Hyprland desktop shell written in Go and GTK4. Read `README.md` and `docs/architecture.md` first.

- `cmd/`: entry points for the shell, the command line, the light apps, the games, the assistant and the keyring service.
- `internal/shell`, `internal/apps`, `internal/games`: state and logic without GTK; their views are in `internal/ui`, `internal/lightui` (run by `internal/appui`) and `internal/gamesui`.
- `internal/hypr`, `internal/system` and others: Hyprland IPC, D-Bus and system services.
- `ui/`: Blueprint layouts, the generated `.ui` files, CSS, themes and icons.
- `config/`: sample configuration and desktop entries; `scripts/`: build and session tools; `website/`: the static website.
- `design/ui.md`: the look and the interaction rules (tokens, type, marks, controls, where errors show); follow it for UI changes. Controls are shared CSS classes (`outlined`, `suggested-action`, `plain`, `tool`, `segmented`, `menu-item`, `mark`, `kicker`) sized by `small`, `tight` or `large`, and pieces of several widgets (sections, menus) come from `internal/uikit`: use them, never restate a control's look or size in a window's rules.
- Tests live next to the Go sources, named `*_test.go`.

## Build and Development Commands

Use Go 1.26.10 or later (`go.mod` asks for it: the first 1.26 whose crypto/x509 refuses the compromised eMudhra intermediate, CVE-2026-111943); running the UI needs Hyprland, GTK4 and gtk4-layer-shell.

- `make build`: builds the programs with `CGO_ENABLED=0` into `bin/`.
- `make test`: runs the Python session script tests, `go vet` and the Go tests with the race detector; needs a C compiler.
- `go test ./internal/shell`: checks one package only.
- `make generate`: compiles `.blp` into `.ui` with `blueprint-compiler`; after changing a layout, commit both.
- `make i18n`: gathers the translatable text into `po/inua.pot` and updates the catalogs in `internal/i18n/locales`.
- `make nested`: runs in a nested Hyprland window; `make run`: runs in the current Hyprland session.
- `bin/inua-shell -ui-dir ui`: reads layouts and styles from disk.

## Local shell development

For an Inua shell change, build the project shell directly with `CGO_ENABLED=0 go build -o bin/inua-shell ./cmd/inua-shell`. Do not rebuild or switch the NixOS system merely to try a shell change; a system generation is a separate task.

When the user asks to replace the running shell, start the newly built `bin/inua-shell` in the existing desktop session. Use the existing session's Wayland and compositor environment, and carry over the GTK library environment from the system package wrapper (including `PUREGOTK_LIB_FOLDER` and `LD_LIBRARY_PATH` on NixOS). After replacing it, verify the process is still running, inspect its log, and exercise the changed surface (for overview, open it and check `inua call shell state`) before reporting success. A process briefly starting is not sufficient. Prefer the shell's in-place restart when it will execute the intended binary; a store-installed shell's restart otherwise re-executes its old store path. If the user explicitly asks to stop and replace the shell, that authorizes stopping the shell process; do not stop the compositor or other applications.

## Code Style and Architecture

Format Go with `gofmt` and follow standard naming: exported identifiers start with a capital letter, package names are short and lower case. Blueprint and CSS use two-space indentation, and colours refer to theme tokens.

Services and state must not import GTK. GTK calls run on the main thread; background results come back through the existing `gtkx.Post` or `gtkx.Call`. Windows, workspaces and focus follow the compositor's state. Implement the needed behaviour directly; do not add wrappers that only rename, or duplicate state.

Text the user reads is translatable: in Go through `internal/i18n` (`i18n.T`, `i18n.Tf`, `i18n.Nf`, `i18n.M`), in Blueprint as `_("…")`; run `make i18n` and commit `po/inua.pot` and the catalogs with the change. See `docs/i18n.md`. Run `make i18n` before every commit that touches a `.go` or `.blp` file, even one that adds no text: the catalogs record each string's file and line, so moving code shifts them, and CI fails when the committed catalogs differ from what `make i18n` writes.

Icons: when an icon is needed, use the SVG from Phosphor Icons (https://phosphoricons.com, MIT, the regular weight) by default. The shell's own icons are listed in `scripts/phosphor-icons.sh`, which copies them into `ui/icons/` under the freedesktop name the shell asks for (`NAME-symbolic.svg`); add a line to its list, run it, and commit the SVG. Use another source only when Phosphor has nothing fitting, and say so.

## Start-up Time

A light app's window should be up with its content about a second after launch. `docs/performance.md` has where the time goes, what was done and how to measure it; for a new app or view:

- Run through `appui.Run` (or `appui.Register`): it binds GTK lazily, sets the icon theme before the application starts, parses the style while GTK reads the desktop's icon theme, and turns accessibility off when nothing uses it. Do not set `gtk-icon-theme-name` or load style sheets again yourself.
- Before the first frame, only build the window: files, D-Bus calls, processes and network go on goroutines, their results back through `gtkx.Post`. Work that can begin while GTK starts (reading a large icon theme) goes in `Prepare` (`appui.Preparer`).
- Show real content in the first frame or soon after it, never placeholder numbers (System Monitor's first sample came from readings microseconds apart).
- Long lists use `GtkListView`/`GtkGridView` with a factory; fill an empty view a screenful first and the rest in parts (`filesui` `refill`), and change a model with one `Splice` per change, not item by item.
- Desktop-theme icons (files, other apps) come from a `GtkIconTheme` of the desktop's alone, as Files does; everything else from the Phosphor set.
- Do not write files at every start when their content has not changed (`style.IconTheme` keeps a sum).
- Check a start-up change by measuring it: temporary marks at the first frame and when the content shows, the old and the new build in turns in a nested session, medians of several launches; keep the marks out of commits.

## Testing

Use the Go standard library's `testing`; name test functions `TestXxx`. Add behaviour regression tests for logic changes, using temporary directories, fake services and the private D-Bus of `internal/dbustest`; tests that need `dbus-daemon` are skipped without it. There is no coverage threshold.

Tests must pass wherever the temporary directory is. A Unix socket's path holds at most 107 bytes, so a socket, and whatever makes one (a fake Hyprland, gpg-agent, a Broadway display), goes in `sockdir.New(t)`, not in `t.TempDir()`, which is too deep under a long `TMPDIR`; `dbustest` does so for its bus. Do not assume the temporary directory is outside a Git checkout either.

Documentation, wording, simple logging, and visual or interaction changes to the UI do not get new automated tests. Check UI changes by hand in a nested session and note the steps. Do not verify an implementation by connecting to a database or starting a PostgreSQL container.

## Branches

Work on the current branch (`master`). Never create, switch, or check out a branch, a feature branch, or a worktree unless the user explicitly asks for one in that turn. Do not "port" work by making a branch: make the change here. Pull requests, when asked for, come from this branch.

## Commits and Pull Requests

History uses both `fix(dock): ...`, `feat: ...`, `docs: ...` and "Component: what changed". A commit title says briefly what behaviour changed; keep each commit to one topic.

A PR explains the problem, the behaviour after the change and how it was verified; link the related issue if there is one. Attach screenshots for UI changes, and note any environment the change was not run in. When configuration or command behaviour changes, update the samples and documentation with it.

## Configuration and Operational Boundaries

Do not commit secrets, local user names or local absolute paths. Do not run binaries downloaded from the internet without explicit permission. Install and session-setup commands write to user or system directories; do not run them as ordinary build checks.
