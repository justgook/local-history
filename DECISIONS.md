# DECISIONS.md

## Active Decisions

### CLI and configuration stack

- Use `cobra` for CLI command structure and help output
- Use `viper` for config file loading and environment variable overrides
- Follow Twelve-Factor style precedence: flags override env vars, env vars override config file, config file override defaults

### Initial runtime settings

- Bootstrap config during Cobra persistent pre-run so all subcommands share the same runtime settings
- Support optional config discovery from the current directory, the home directory, and `~/.config/history`
- Start with `history-dir` and `debounce` as shared settings because later Git and watcher features will use them directly

### Step 1 scope

- Keep subcommands as placeholders until the Git wrapper exists
- Validate the CLI skeleton with a real built binary to match the `history --help` task requirement closely

### Module identity

- Use `github.com/justgook/local-history` as the Go module path so the repository path and imports stay aligned from the start

### Git wrapper strategy

- Use the system Git binary through a dedicated `internal/git` client rather than spreading shell calls across commands
- Set Git author and committer identity via per-command environment variables for history commits instead of modifying Git config

### Ignore strategy

- Centralize ignore behavior in `internal/ignore` with directory-name ignores plus basename glob ignores
- Treat ignored directory names as matching anywhere in the project tree, not only at the root
- Stage explicit included paths with `git add -f -A -- <paths...>` so local-history snapshots are not accidentally shaped by the user's `.gitignore` or global Git excludes
- Merge current filesystem paths with already tracked history paths before staging so deletions can still be recorded without reintroducing ignored files

### Step 2 scope

- Wire only `init` and `snapshot` to real behavior for Step 2 validation; keep the rest of the command tree lightweight until later tasks require those flows

### Step 3 scope

- Apply the shared ignore matcher to manual snapshot staging first; watcher integration will reuse the same matcher in later steps

### Snapshot service strategy

- Move the manual snapshot orchestration into `internal/snapshot` so command handlers stay thin and future watch/checkpoint flows can reuse the same behavior
- Determine changed file count from Git status before committing so user-facing output can stay readable without exposing raw Git output
- Filter ignored status entries after staging because `.history/` can still appear as an untracked working-tree path even when it is never staged

### Step 4 scope

- Keep Step 4 focused on the snapshot command and note the temporary validation deviation until `history log` is implemented in Step 6

### Checkpoint strategy

- Reuse the snapshot service for checkpoints so staging, ignore filtering, and empty-change detection stay identical between `snapshot` and `checkpoint`
- Keep checkpoint messages user-readable in CLI output while preserving the required `checkpoint: <message>` commit format internally

### Step 5 scope

- Implement `history checkpoint` now, while leaving history browsing commands for Step 6 as planned

### History browsing output

- Keep `history log` compact with short hashes, UTC timestamps, and full commit messages on one line
- Keep `history show` structured and readable with explicit labels for commit, time, message, summary, and changed files
- Return `no diff` from `history diff` when Git produces an empty diff so the CLI stays explicit about the result

### Step 6 scope

- Use the existing Git wrapper methods for log/show/diff rather than adding a separate presentation layer beyond lightweight command formatting

### Restore interaction model

- Warn about unsnapshotted changes before full restore, then prompt with the required `This will overwrite current files. Continue? [y/N]` confirmation
- Treat file restore as lower risk: restore the requested file directly without the full-project confirmation prompt
- Keep restore command output concise with explicit `restored project from ...`, `restored file: ...`, and `restore cancelled` messages

### Step 7 scope

- Implement full-project and single-file restore now, while leaving watcher-driven restore safety improvements for later hardening work if needed

### Watcher strategy

- Build `internal/watcher` directly on `fsnotify` and emit generic project change signals instead of trying to model exact final diffs from noisy filesystem events
- Reuse the shared ignore matcher while walking directories and while handling incoming events so ignored paths are filtered both at registration time and at event time
- Add watches recursively for newly created directories to keep the watcher aligned with changing project structure
- Keep watcher channels buffered and drop excess events rather than blocking the fsnotify loop; debounce will collapse bursts later anyway

### Step 8 scope

- Validate watcher behavior with focused package tests before the watch command exists, covering file edits, ignored directories, and new subdirectories

### Debounce strategy

- Keep debounce in its own package so watcher noise handling can be tested independently from fsnotify behavior
- Use a resettable timer with a dirty flag so bursts collapse into one callback while later quiet periods can still produce additional callbacks
- Make `Stop()` clear pending work and prevent future callbacks so watch mode can shut down cleanly

### Step 9 scope

- Validate debounce with focused unit tests before integrating it into the long-running `history watch` command

### Watch command integration

- Keep watch orchestration in `cmd/watch.go` for now because the current coordination is small and directly tied to CLI output behavior
- Print `change detected` once per debounce window instead of once per raw watcher event to avoid noisy output during save bursts
- Serialize snapshot callback execution with a mutex so overlapping debounce callbacks cannot race Git operations
- Exit watch mode cleanly on `SIGINT` and `SIGTERM`

### Step 10 scope

- Validate watch mode end-to-end with temporary directories and a shortened debounce duration, including both single-edit and burst-edit scenarios

### Edge-case hardening

- When snapshot path discovery finds no included or tracked project files, skip `git add` entirely instead of falling back to `.` so `.history/` internals are never staged in empty projects
- Cover rename and delete behavior at the snapshot-service level, where tracked-file merging and Git staging decisions are made
- Cover temp-file save patterns at the watcher level by simulating write-then-rename-over-target behavior

### Step 11 scope

- Use focused tests plus temporary-directory command validation to harden noisy save patterns, rename/delete handling, duplicate-event behavior, and empty-snapshot safety before the final cross-platform review

### Cross-platform path handling

- Normalize restore file arguments by converting backslashes to forward slashes, cleaning the repo-relative path, rejecting absolute paths, and rejecting `..` escapes
- Keep repo-internal file paths slash-normalized when talking to Git, even if the user entered platform-specific separators
- Lean on `filepath` for local filesystem traversal and root-relative path calculations, while using slash-normalized paths for Git-facing operations and CLI output

### Step 12 scope

- Validate cross-platform-sensitive behavior primarily through path-focused tests and command-level restore checks, since Linux/macOS/Windows runtime verification is not available in this environment

### Final polish decisions

- Use `git add --pathspec-from-file=- --pathspec-file-nul` for snapshot staging so large projects do not rely on an ever-growing argv list
- Treat full restore as an exact project-state rollback by removing included project files that are not present in the target snapshot after Git restores tracked files
- Skip symlinked directories when registering watches so local-history does not recurse outside the project root through links

### Post-MVP planning structure

- Keep `TASKS.md` as the completed MVP implementation record and place new feature planning in `ROADMAP.md` plus feature-specific task docs
- Record post-MVP architectural decisions in this file so later feature docs can stay focused on execution details

### TUI feature direction

- Build the first TUI as `history watch --tui` so it reuses the existing watch, debounce, ignore, and snapshot behavior instead of creating a separate application mode
- Use a spatial multi-panel drill-in layout: history list first, file list second, diff/content preview third, with deeper panels appearing on the right as the user enters each level
- Keep the first TUI milestone read-only for browsing and live updates; postpone destructive restore actions, tagging, renaming, and branching until the navigation model is stable
- Prefer built-in Git diff rendering for the first TUI milestone and treat `delta` as a possible later optional renderer rather than an initial dependency
- Show relative timestamps in the UI alongside absolute ordering to make history feel more readable and human-friendly

### Timeline metadata direction

- Plan for later user-facing metadata such as tags and friendly labels on history entries, but do not mutate original snapshot/checkpoint commit message formats during the first TUI milestone
- Treat timeline branching after rollback as a separate feature track that requires an explicit model decision before implementation

### Watch session extraction

- Extract watch orchestration into `internal/watchsession` so plain CLI watch mode and the future TUI can share the same watcher, debounce, and snapshot flow
- Emit typed session events such as watching, change detected, snapshot start, snapshot created, snapshot skipped, snapshot failure, and fatal watch error instead of coupling future consumers to direct CLI printing
- Keep fatal watcher errors as run-ending failures, while snapshot creation failures remain non-fatal events so watch mode can continue after a transient snapshot problem

### TUI shell structure

- Introduce the first TUI as a `--tui` flag on `history watch` so the command surface stays stable while the presentation mode changes
- Start Phase B with a minimal Bubble Tea shell that shows the future three-panel layout and live watch status before wiring commit/file/diff data into the panels
- Use Bubble Tea with `bubbles/help`, `bubbles/key`, and `lipgloss` for the first shell so the app already has key help, alt-screen behavior, and reusable panel styling
- Keep the first TUI shell focused on live watch feedback and clean startup/shutdown behavior; history data loading begins in the next phase

### TUI history panel

- Use `bubbles/list` for the history panel so selection, keyboard navigation, and future expansion to richer browsing behavior come from a proven component
- Treat snapshot entries as time-first items in the TUI by showing relative timestamps like `20s ago`, while checkpoints keep their user-supplied message as the primary title
- Refresh the history list on TUI startup and again after each created snapshot so watch-mode browsing already feels live before deeper panels are implemented
- Reuse the preview and files placeholders to echo the currently selected history entry, which preserves the spatial layout while Phase D is still pending

### TUI file drill-in

- Load changed files for the selected history entry through the existing `internal/git.Client.Show` API before adding any new Git-specific file browser methods
- Keep history and files as separate list models with explicit focus switching so the layout already behaves like a spatial drill-in instead of a single overloaded list
- Trigger file-list loading when the selected history entry changes, cache the loaded commit details by revision, and auto-select the first changed file when files become available
- Keep the preview panel descriptive for now by reflecting the selected history entry, selected file, and commit summary until Phase E adds real diff rendering

### TUI interaction fixes

- Refresh relative-time labels on a one-second Bubble Tea tick so snapshot entries continue aging in place even when no new filesystem events arrive
- Route keyboard navigation only to the currently focused panel so moving inside the files list no longer changes the history selection underneath it

### TUI diff preview

- Add file-scoped patch loading to `internal/git.Client` with `ShowPatch(rev, filePath)` and keep the path validation rules aligned with restore-path safety
- Render the selected file patch directly in the preview panel using a Bubble Tea viewport so large diffs can scroll without leaving the TUI layout
- Start with in-process diff styling based on unified-diff line prefixes (`+`, `-`, `@@`, headers) instead of introducing `delta` as a required renderer
- Treat preview loading and patch content as cached per revision and file path so reselecting files stays responsive during watch mode

### TUI adaptive layout

- Let the watch TUI switch between a wide horizontal three-panel layout and a stacked vertical layout when terminal space is limited
- Compute panel widths and heights from the actual Bubble Tea window size so the interface stays inside the available terminal bounds instead of assuming a large screen
- Keep preview, history, and files models resized from the same layout calculation so list areas and diff viewport remain scrollable even in smaller terminals

### TUI panel presentation

- Replace stacked fallback layout with a single horizontal panel strip that keeps the focused panel centered while leaving small peeks of neighboring panels visible
- Animate horizontal offset changes between focused panels so the TUI feels like a scrolling workspace rather than a hard panel swap
- Crop the rendered panel strip to the available terminal width with ANSI-aware slicing so panel borders and colored diff content remain intact during the sliding effect
- Size each panel from a preferred width instead of stretching every focused panel to the full terminal width: history stays compact, files stays medium, and preview can stay wider when space allows
- Collapse panel gaps down to zero on narrow terminals so adjacent borders can visually touch when horizontal space is tight
- Keep all three panels the same height during sliding so focus changes do not cause vertical jumps in the interface
- Keep panel widths stable across focus changes; only the preview panel may expand, and only when all three panels already fit inside the terminal without scrolling
- Guarantee that the focused panel is always fully visible on screen; scrolling should begin only when the total stable panel widths exceed the available width
- Validate panel visibility with width-spanning tests so every focus state keeps the full bordered panel inside the viewport across narrow and wide terminal sizes

### TUI follow-latest behavior

- Start the TUI with follow-latest enabled so watch mode behaves like a live timeline by default
- Let users toggle follow-latest with a dedicated keybinding instead of forcing auto-jumps while they browse older history
- When follow-latest is disabled, preserve the selected commit and selected file across live history reloads whenever those items still exist

### TUI list presentation polish

- Render history and file rows as single-line entries to keep the panels denser and visually steadier during navigation
- Truncate long rows to the available panel width with an ellipsis instead of wrapping to a second line
- Keep file status meaning in color only for now: add, modify, delete, and rename use distinct colors without adding extra status text to the row

### TUI checkpoint conversion

- Allow converting a selected snapshot into a checkpoint directly from the history panel through a modal text input flow
- Use Enter to confirm and Esc to cancel the modal so the interaction stays keyboard-first and lightweight inside the TUI
- Rewrite the local-history commit message to `checkpoint: <message>` so the converted entry becomes a real checkpoint in `.history/`, not just a visual label

## Notes

- Record notable implementation choices here as the project evolves
