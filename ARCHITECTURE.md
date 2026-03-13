# ARCHITECTURE.md

## System Summary

This project is a Go CLI tool that provides automatic local project history by storing Git commits in `.history/` and monitoring the project directory for file changes.

The system should feel like editor local history, but for the whole project.

---

## Design Principles

1. **Use Git as storage, not as UX**
   - Git provides efficient snapshots, diffing, restore, and integrity.
   - The CLI should expose a local-history workflow, not raw Git complexity.

2. **Keep user Git independent**
   - Never modify `.git`
   - Never assume the project is already a Git repo
   - Store everything in `.history`

3. **Snapshot settled states**
   - Filesystem events are noisy
   - Commit only after a quiet period
   - Prefer stable snapshots over exact event semantics

4. **Be safe by default**
   - Avoid empty commits
   - Warn before destructive restore
   - Allow file-level restore

---

## Main Components

### 1. CLI layer

Responsible for:
- argument parsing
- command dispatch
- user-facing output
- interactive confirmations
- config file loading
- environment variable overrides

Recommended libraries:
- `cobra` for command structure and help output
- `viper` for config file and environment variable support

Configuration should follow Twelve-Factor principles where practical:
- allow environment variables for runtime settings
- support config files without requiring them
- keep command flags as the highest-precedence override

Suggested command files:
- `cmd/config.go`
- `cmd/init.go`
- `cmd/watch.go`
- `cmd/snapshot.go`
- `cmd/checkpoint.go`
- `cmd/log.go`
- `cmd/show.go`
- `cmd/diff.go`
- `cmd/restore.go`

Suggested support packages:
- `internal/config`

---

### 2. Git wrapper

Package: `internal/git`

Responsibilities:
- isolate all Git command handling
- centralize `--git-dir` and `--work-tree`
- provide clean Go methods for higher-level code

Suggested API:

```go
type Client struct {
    RootDir    string
    HistoryDir string
}

func (c *Client) InitRepo() error
func (c *Client) AddAll() error
func (c *Client) HasChanges() (bool, error)
func (c *Client) CommitSnapshot(t time.Time) error
func (c *Client) CommitCheckpoint(message string) error
func (c *Client) Log() ([]Commit, error)
func (c *Client) Show(rev string) (SnapshotDetails, error)
func (c *Client) Diff(a, b *string) (string, error)
func (c *Client) Restore(rev string) error
func (c *Client) RestoreFile(rev, path string) error
```

### Why a wrapper matters

Without a wrapper, Git command logic leaks everywhere and becomes hard to test and maintain.

---

### 3. Ignore system

Package: `internal/ignore`

Responsibilities:
- decide whether a path should be watched
- decide whether a path should be staged/restored
- centralize hardcoded ignore rules
- later support `.historyignore`

Recommended approach:
- maintain both:
  - directory-name ignores
  - glob/pattern ignores

Suggested API:

```go
type Matcher struct {
    // config
}

func NewDefaultMatcher() *Matcher
func (m *Matcher) Ignored(path string, isDir bool) bool
```

### Important note

Watch filtering and Git staging filtering should share the same ignore logic as much as possible.

---

### 4. Watcher

Package: `internal/watcher`

Responsibilities:
- recursively register directories
- listen to `fsnotify`
- convert noisy file events into generic change notifications
- add watches for newly created directories
- ignore excluded paths early

Suggested API:

```go
type Event struct {
    Path string
    Op   string
}

type Watcher struct {
    // internals
}

func New(root string, matcher *ignore.Matcher) (*Watcher, error)
func (w *Watcher) Events() <-chan Event
func (w *Watcher) Errors() <-chan error
func (w *Watcher) Close() error
```

### Watcher behavior model

Do not treat watcher events as precise diff entries.

Treat them as:
- “something changed in the project”

This reduces complexity and improves robustness.

---

### 5. Debounce controller

Package: `internal/debounce`

Responsibilities:
- receive change signals
- collapse bursts of events
- emit a single trigger after quiet period

Suggested API:

```go
type Debouncer struct {
    // internals
}

func New(duration time.Duration, fn func()) *Debouncer
func (d *Debouncer) Trigger()
func (d *Debouncer) Stop()
```

### Why separate debounce from watcher

This makes behavior easier to test independently and keeps the watcher simple.

---

### 6. Snapshot service

Package: `internal/snapshot`

Responsibilities:
- coordinate ignore, Git staging, commit creation, and reporting
- provide operations for:
  - automatic snapshot
  - manual snapshot
  - checkpoint
  - maybe later retention and cleanup

Suggested API:

```go
type Service struct {
    Git     *git.Client
    Ignore  *ignore.Matcher
}

func (s *Service) SnapshotNow() (Result, error)
func (s *Service) Checkpoint(message string) (Result, error)
```

`Result` can include:
- whether a commit was created
- commit hash
- number of changed files
- message

---

## Data Flow

### Manual snapshot

1. CLI command invoked
2. snapshot service stages files
3. Git wrapper checks changes
4. if changed, commit
5. return result
6. CLI prints result

### Watch mode

1. watcher emits change signal
2. debounce timer resets
3. quiet period ends
4. snapshot service runs automatic snapshot
5. CLI prints created/skipped status

### Restore

1. CLI checks for unsnapshotted changes
2. user confirmation for full restore
3. Git wrapper restores full tree or file
4. CLI prints result

---

## Recommended Git Strategy

Use system Git first.

### Reasons
- simpler MVP
- mature behavior
- better compatibility
- easier to debug with manual commands

All calls should look conceptually like:

```bash
git --git-dir=.history --work-tree=. <command>
```

### Commands likely needed
- `init`
- `add -A`
- `status --porcelain`
- `commit -m ...`
- `log`
- `show`
- `diff`
- `restore` or checkout-style equivalent

Use one compatibility strategy consistently.

---

## Output Design

The tool should feel informative but not noisy.

### Good examples

```text
watching project...
change detected
snapshot created: 3 files changed
```

```text
no changes to snapshot
```

```text
checkpoint created: before refactor
```

### Avoid
- dumping raw Git output directly
- showing duplicate watcher events
- overly verbose logs during save bursts

---

## Safety Model

### Full restore
Potentially destructive.

Requirements:
- warn clearly
- ideally detect unsnapshotted changes
- require explicit confirmation

### File restore
Lower risk.

Requirements:
- restore only selected file
- preserve everything else

---

## Testing Priorities

## Documentation Tracking

Maintain lightweight project docs alongside code changes:
- `PROGRESS.md` records what step is in progress, what was validated, and what remains
- `DECISIONS.md` records implementation decisions that affect future work

Update both documents whenever a step is completed or a significant implementation choice is made.

---

## Testing Priorities

Test these components independently where possible:

### Git wrapper
- repo init
- empty change detection
- commit creation
- show/diff/restore

### Ignore matcher
- ignored directory names
- ignored glob patterns
- nested paths

### Debouncer
- many triggers collapse into one
- quiet period executes callback once

### Watcher
- detects real changes
- ignores excluded paths
- adds new directories

### End-to-end
- init → watch → edit → auto snapshot
- checkpoint creation
- file restore
- full restore warning flow

---

## Key Risks

1. **Watcher event storms**
   - solved by debounce

2. **Recursive self-triggering from `.history`**
   - solved by ignore filter

3. **Empty commits**
   - solved by `HasChanges()`

4. **Destructive restores**
   - solved by confirmation and file-level restore

5. **Platform-specific path issues**
   - solve with `filepath` consistently

---

## Suggested MVP Order

1. CLI skeleton
2. Git wrapper
3. init
4. snapshot
5. log/show/diff
6. restore
7. ignore matcher
8. watcher
9. debounce
10. watch command
11. edge-case hardening

This order minimizes complexity and keeps each layer testable.

---

## Final Goal

The finished tool should let a developer run:

```bash
history init
history watch
```

Then work normally while automatic snapshots are created in `.history/`.

Later they should be able to inspect and recover history with:

```bash
history log
history show <commit>
history diff <commit1> [commit2]
history restore <commit>
history restore <commit> --file <path>
```
