# TASKS.md

## Goal

Implement a Go CLI tool named `history` that provides automatic project-level local history using Git stored in `.history/`.

## Execution Rules

Work in small increments. After each step:

1. implement
2. run/build
3. validate behavior
4. note any deviations
5. update `PROGRESS.md` and `DECISIONS.md` when progress or design choices change

Do not jump ahead if the current step is not working.

---

## Step 1 — Create project skeleton

- Create Go module
- Add CLI entrypoint
- Add Cobra/Viper-based command structure
- Add config bootstrap with environment variable support
- Add placeholders for:
  - init
  - watch
  - snapshot
  - checkpoint
  - log
  - show
  - diff
  - restore

### Validation
- `go build ./...` succeeds
- `history --help` shows commands
- config bootstrap runs without requiring a config file

---

## Step 2 — Implement Git wrapper

Create `internal/git` with methods for:

- `InitRepo()`
- `AddAll()`
- `HasChanges()`
- `CommitSnapshot()`
- `CommitCheckpoint(message string)`
- `Log()`
- `Show(commit string)`
- `Diff(a, b string)`
- `Restore(commit string)`
- `RestoreFile(commit, path string)`

### Rules
- Always operate with:
  - `--git-dir=.history`
  - `--work-tree=.`
- Never touch `.git`

### Validation
- `history init` creates `.history`
- `history snapshot` creates commit after file change

---

## Step 3 — Implement ignore filtering

Create `internal/ignore`.

Initial ignored paths/patterns:

- `.history`
- `.git`
- `node_modules`
- `build`
- `dist`
- `*.tmp`
- `*.swp`
- `*.cache`

### Validation
- ignored files are not committed
- `.history` is never recursively tracked

---

## Step 4 — Implement manual snapshot flow

Command:
- `history snapshot`

Behavior:
- stage all non-ignored files
- skip if nothing changed
- commit message:
  - `snapshot: <ISO timestamp>`

### Validation
- change file
- run snapshot
- verify `history log`

---

## Step 5 — Implement checkpoints

Command:
- `history checkpoint <message>`

Behavior:
- stage all non-ignored files
- skip if nothing changed
- commit message:
  - `checkpoint: <message>`

### Validation
- checkpoint appears in log with readable message

---

## Step 6 — Implement log/show/diff

Commands:
- `history log`
- `history show <commit>`
- `history diff <commit1> [commit2]`

### Validation
- log shows commits
- show lists changed files
- diff works for two commits and commit vs working tree

---

## Step 7 — Implement restore

Commands:
- `history restore <commit>`
- `history restore <commit> --file <path>`

### Rules
- full restore warns before overwrite
- file restore only changes selected file
- warn if unsnapshotted working changes exist

### Validation
- restore full project to old state
- restore a single file without affecting others

---

## Step 8 — Implement watcher

Create `internal/watcher` using `fsnotify`.

Behavior:
- recursive watch
- ignore excluded directories
- treat fs events as dirty signals
- support create/write/remove/rename
- add watches for newly created directories

### Validation
- file edits generate dirty signal
- ignored directories do not trigger snapshots

---

## Step 9 — Implement debounce

Create `internal/debounce`.

Behavior:
- 10 second quiet period
- reset timer on each incoming change
- snapshot only once after burst of events

### Validation
- many rapid file saves produce one snapshot

---

## Step 10 — Implement watch command

Command:
- `history watch`

Behavior:
- start recursive watcher
- debounce changes
- create automatic snapshots
- print useful status lines

Example:
- `watching project...`
- `change detected`
- `snapshot created: 3 files changed`

### Validation
- edit a file
- wait 10s
- verify new snapshot

---

## Step 11 — Harden edge cases

Handle:
- editor temp-file save patterns
- renames
- deleted files
- duplicate events
- empty commits
- new directories added during watch

### Validation
- test with multiple editors if possible
- ensure no snapshot storms

---

## Step 12 — Cross-platform review

Check behavior for:
- Linux
- macOS
- Windows path handling

### Validation
- avoid shell-only assumptions
- keep Git command invocation portable

---

## Final acceptance checklist

- [ ] `history init` works
- [ ] `history snapshot` works
- [ ] `history checkpoint` works
- [ ] `history log` works
- [ ] `history show` works
- [ ] `history diff` works
- [ ] `history restore` works
- [ ] `history restore --file` works
- [ ] `history watch` works
- [ ] debounce works
- [ ] ignore logic works
- [ ] empty commits are skipped
- [ ] `.history` is never tracked
