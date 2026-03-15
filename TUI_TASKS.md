# TUI_TASKS.md

## Goal

Implement a Charmbracelet-based terminal UI for `history watch` that provides a live, drill-in browser for local history.

The interaction model should feel spatial:
- panel 1 shows history entries
- entering a history entry reveals panel 2 with changed files
- entering a file reveals panel 3 with diff or file-content preview
- older panels remain visible on the left so the user keeps orientation while moving deeper

This work starts as a read-only browser with live updates. Branching, tagging, and history-item renaming are future extensions and should not block the first TUI milestone.

## Current Phase

- Phase A completed: watch session extraction now lives in `internal/watchsession`
- Phase B completed: `history watch --tui` opens the first Bubble Tea shell with three placeholder panels and live watch status
- Phase C completed: the left panel now loads and navigates real history entries with relative timestamps
- Phase D completed: entering a history entry now reveals changed files in the middle panel with separate focus and cached commit details
- Phase E completed: the preview panel now renders and scrolls the selected file diff with in-process color styling
- Phase F completed: live refresh keeps pinned browsing stable and follow-latest keeps the newest snapshot selected by default
- Next phase: metadata and presentation polish

---

## Phase A - Watch session extraction

- extract the existing watch loop from `cmd/watch.go`
- create a reusable watch session/controller package
- emit typed events for:
  - watcher activity
  - debounce state
  - snapshot created
  - snapshot skipped
  - watch errors
- keep the existing non-TUI watch output working through the same controller

### Validation
- `history watch` still behaves as it does today
- the extracted controller can drive both plain CLI output and a future TUI

---

## Phase B - TUI shell

- add `bubbletea`, `bubbles`, and `lipgloss`
- add `history watch --tui`
- start the watch session and TUI together
- render a basic frame with:
  - history panel
  - files panel placeholder
  - preview panel placeholder
  - status/help footer

### Validation
- `go build ./...` succeeds
- `history watch --tui` opens and exits cleanly
- watch mode still reacts to file changes while the TUI is running

---

## Phase C - History panel

- load commit history from `internal/git`
- render snapshots and checkpoints as selectable items
- show both absolute ordering and relative time such as `20s ago`
- preserve useful text hierarchy so the list feels readable, not raw

### Validation
- history entries load from `.history/`
- newest entries are easy to identify
- selection changes update TUI state without blocking

---

## Phase D - Drill into files

- entering a history entry activates the files panel
- show changed files for the selected history item
- keep a visible history panel on the left while files are shown in the middle
- support moving back and forth between panels without losing context

### Validation
- selecting a commit shows its changed files
- returning to the history panel keeps the user oriented

---

## Phase E - Diff preview

- add a Git client method for file-scoped patch rendering
- show colorized diff output for the selected file in the right panel
- handle large diffs with scrolling and clipping
- keep the preview readable in narrow terminal widths

### Validation
- selecting a file shows the expected diff
- add/delete/modify cases render clearly
- no external diff binary is required for the first milestone

---

## Phase F - Live updates and follow mode

- refresh history when watch mode creates new snapshots
- keep the current drill-in selection stable while browsing older history
- add follow-latest behavior for users who want the newest snapshot automatically selected
- show status such as dirty project, snapshot running, snapshot created, and errors

### Validation
- editing files while TUI is open updates the history list after debounce
- browsing an older commit does not unexpectedly reset focus

---

## Later work - Metadata and branching

### Tags and friendly labels

- design tags for history entries
- design user-facing labels or renamed titles for entries
- preserve the original `snapshot:` and `checkpoint:` commit message contract unless a future decision explicitly changes it

### Timeline branching

- define what should happen after rollback followed by new snapshots
- decide whether to expose real Git branches in `.history/` or a higher-level timeline model
- design the UI for switching or forking timelines

---

## Notes

- Prefer built-in Git diff rendering first
- Evaluate optional `delta` integration only after the in-process preview is solid
- Keep feature work incremental and keep plain CLI workflows usable throughout
