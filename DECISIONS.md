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

## Notes

- Record notable implementation choices here as the project evolves
