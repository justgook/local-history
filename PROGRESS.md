# PROGRESS.md

## Current Step

- Step 12 - Cross-platform review

## Status

- Completed

## Validation Log

- Added Go module and Cobra/Viper-based CLI skeleton
- Ran `go build ./...` successfully
- Built the local binary and verified `./history --help` shows the expected command tree
- Config bootstrap succeeds without requiring a config file
- Updated the module path to `github.com/justgook/local-history`
- Added `internal/git` with Git command isolation through `--git-dir` and `--work-tree`
- Wired `history init` to create `.history/`
- Wired `history snapshot` to stage changes, skip empty snapshots, and commit with the required timestamp prefix
- Rebuilt successfully with `go build ./...`
- Validated Step 2 in a temporary directory: `history init` created `.history`, then `history snapshot` created a `snapshot:` commit after a file change
- Added `internal/ignore` with default directory and glob-based ignore rules
- Updated snapshot staging to use the shared ignore matcher for both filesystem walking and tracked-file filtering
- Rebuilt successfully after integrating ignore logic
- Validated Step 3 in a temporary directory: ignored files in `build/`, `dist/`, `node_modules/`, and `*.tmp` were excluded while normal files were committed
- Added `internal/snapshot` to coordinate snapshot staging, ignore filtering, change detection, and commit creation
- Wired `history snapshot` to the shared snapshot service instead of embedding the full flow in the command handler
- Filtered ignored status entries after staging so `.history/` and other ignored paths do not produce false-positive snapshot work
- Rebuilt successfully with `go build ./...`
- Validated Step 4 in a temporary directory: first snapshot created a commit, a second snapshot with no edits was skipped, and a later file modification produced a second `snapshot:` commit
- Deviation: `history log` is still scheduled for Step 6, so Step 4 verification used `git --git-dir=.history --work-tree=. log` directly to confirm the created commits
- Extended `internal/snapshot` with reusable checkpoint creation on top of the same staging and ignore flow used by snapshots
- Wired `history checkpoint` to create `checkpoint:` commits and skip empty checkpoint requests cleanly
- Rebuilt successfully with `go build ./...`
- Validated Step 5 in a temporary directory: `history checkpoint "before refactor"` created the expected commit message and a second run with no edits was skipped
- Wired `history log` to show commit hash, timestamp, and message using the shared Git wrapper
- Wired `history show <commit>` to display commit metadata, summary stats, and changed files
- Wired `history diff <commit1> [commit2]` to support commit-to-commit and commit-to-working-tree diffs
- Rebuilt successfully with `go build ./...`
- Validated Step 6 in a temporary directory: `history log` showed snapshot and checkpoint entries, `history show` listed metadata and changed files, and `history diff` worked for both commit pairs and working tree comparisons
- Wired `history restore <commit>` with unsnapshotted-change warning, overwrite confirmation, and full-project restore execution
- Wired `history restore <commit> --file <path>` to restore only the requested file without prompting for full-project confirmation
- Rebuilt successfully with `go build ./...`
- Validated Step 7 in a temporary directory: full restore warned and respected both cancel and confirm responses, and file restore changed only the requested file
- Added `internal/watcher` with recursive directory registration, ignore-aware filtering, and generic change event emission based on `fsnotify`
- Added watcher support for newly created directories so later file changes inside them can be observed
- Added watcher tests covering file edits, ignored directories, and newly created subdirectories
- Validated Step 8 with `go test ./...` and `go build ./...`
- Added `internal/debounce` with timer reset behavior, single callback execution after the quiet period, and safe shutdown handling
- Added debounce tests covering rapid trigger collapse, repeated quiet-period execution, and stop-before-fire behavior
- Validated Step 9 with `go test ./...` and `go build ./...`
- Wired `history watch` to `internal/watcher`, `internal/debounce`, and the shared snapshot service
- Added watch-mode output for `watching project...`, `change detected`, and `snapshot created: N files changed`
- Suppressed duplicate `change detected` lines within a single debounce window while still resetting the debounce timer on every event
- Rebuilt successfully with `go build ./...`
- Validated Step 10 in temporary directories: a single file edit produced one automatic snapshot after the quiet period, and multiple rapid edits produced one `change detected` line and one snapshot
- Hardened empty-snapshot behavior so an empty project no longer stages `.history/` internals when snapshot pathspec resolution finds no project files
- Added snapshot service tests covering empty snapshots, rename handling, and delete handling
- Added watcher test coverage for temp-file rename save patterns
- Validated Step 11 with `go test ./...`, `go build ./...`, a temp-file rename watch-mode simulation, and a rename/delete snapshot simulation
- Hardened file restore path handling in `internal/git` by normalizing slash and backslash input, requiring relative paths, and rejecting paths that escape the project root
- Added Git client tests covering nested restore paths and invalid outside-project restore paths
- Validated Step 12 with `go test ./...`, `go build ./...`, and a temp-directory command validation for nested file restore and outside-path rejection
- Polish pass: full restore now removes later-added project files that are absent from the target snapshot, Git staging now uses `--pathspec-from-file` to avoid large argv growth, and watcher recursion now skips symlinked directories
- Added tests covering restore cleanup of later-added files and watcher behavior around symlinked directories
- Revalidated after polish with `go test ./...` and `go build ./...`

## Notes

- Keep updates small and aligned with `TASKS.md`
- Update this file after each implementation step
- Snapshot staging now walks included files explicitly and merges tracked files so ignore behavior stays independent from user Git ignore files
- Snapshot output now reports changed file count from filtered status entries before commit creation
- Checkpoints now reuse the same stage-and-filter pipeline as snapshots, which keeps ignore and empty-commit behavior aligned
- `history log` prints short hashes for readability while `history show` preserves the full commit hash
- Full restore warning uses the required overwrite prompt and adds a separate unsnapshotted-change warning when applicable
- Watcher events are now normalized into generic change signals with lightweight operation labels rather than being treated as exact diffs
- Debounce now matches the required quiet-period model: each trigger resets the timer, and one callback fires after inactivity
- `history watch` now exits cleanly on interrupt and keeps snapshot execution serialized while watching continues
- Empty snapshot attempts in brand-new projects now skip staging entirely instead of using `.` as a fallback pathspec
- Restore file paths now normalize both `/` and `\` separators before validation, which keeps CLI behavior consistent across platforms while still sending Git slash-style repo paths
- Final acceptance checklist is effectively implemented; remaining work is packaging, polish, and optionally committing the completed changes
- Polish fixes addressed exact full-restore behavior, large-project staging scalability, and watcher safety around symlinked directories
