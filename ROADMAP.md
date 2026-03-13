# ROADMAP.md

## Purpose

This document tracks feature work planned after the MVP defined in `TASKS.md`.

The MVP is considered complete enough for new feature planning. New work should be added here in phases so the finished `TASKS.md` remains a record of the original implementation scope.

---

## Next Focus

### TUI watch mode

Add a Charmbracelet-powered terminal UI for `history watch`.

Goals:
- make local history easier to browse while snapshots continue in the background
- show commit history, changed files, and file diffs in a spatial multi-panel layout
- prepare the product for richer metadata such as tags and renamed history items
- prepare the history model for later timeline branching after rollback

---

## Planned Phases

### Phase 1 - TUI foundation

- add `bubbletea`, `bubbles`, and `lipgloss`
- add a `history watch --tui` mode
- extract the current watch loop into a reusable session/controller package
- feed typed watch events into the TUI instead of printing raw status lines

### Phase 2 - Multi-panel browser

- implement a left-to-right drill-in layout
- left panel shows history entries
- entering a history entry reveals a files panel to the right
- entering a file reveals a diff/content panel to the right
- preserve enough context from the previous level so navigation still feels spatial

### Phase 3 - Live history updates

- refresh the history list when watch mode creates new snapshots
- keep selection stable when browsing older entries
- add a follow-latest mode when the user wants to stay on the newest snapshot
- show friendly watch state such as dirty status, snapshot creation, and failures

### Phase 4 - Metadata and presentation polish

- add relative timestamps such as `20s ago` or `3m ago`
- improve visual hierarchy for snapshots vs checkpoints
- design support for tags on history entries
- design support for renaming or annotating history entries without losing the original commit meaning

### Phase 5 - Timeline branching

- define what happens when the user restores an older snapshot and keeps working
- decide whether to expose real Git branches in `.history/` or a higher-level timeline concept
- design a non-destructive flow for forking history from an earlier point

---

## Guiding Principles

- keep `.history/` as the only storage for local history state
- keep the plain CLI watch flow working even if the TUI is unavailable
- prefer a read-only browser first, then add mutations such as tagging, renaming, restore, and branching
- avoid introducing optional external binaries in the first TUI milestone
- keep the TUI aligned with the existing snapshot, ignore, debounce, and restore rules

---

## Open Design Questions

### Diff rendering

- start with built-in Git diff output rendered inside the TUI
- consider optional `delta` integration later if it improves readability without becoming a hard dependency

### Metadata model

- decide where tags and renamed labels should live
- avoid mutating historical commit messages in place unless the product explicitly supports history rewriting

### Branching UX

- browsing old history is safe and should arrive before any branching feature
- timeline branching needs its own architecture decision because it changes restore semantics and user expectations
