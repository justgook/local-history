## Purpose

This repository contains a Go CLI tool that implements **automatic project-level local history** using Git stored in `.history/`.

Coding agents working on this repository must follow the workflow defined in this document.

---

# Agent Responsibilities

Agents must:

1. Read `ARCHITECTURE.md` before implementing major features
2. Follow `TASKS.md` step-by-step
3. Validate behavior using `TEST_PLAN.md`
4. Prefer small incremental changes
5. Avoid modifying unrelated files

---

# Implementation Strategy

Always follow this workflow:

1. Read the next task in `TASKS.md`
2. Review relevant architecture section
3. Review `DECISIONS.md` and `PROGRESS.md` for current context
4. Implement minimal code required
5. Compile project
6. Validate behavior
7. Run tests from `TEST_PLAN.md`
8. Update `PROGRESS.md` and `DECISIONS.md` with status and notable choices
9. Commit progress

Do not skip steps.

---

# Design Rules

Agents must respect these architectural rules:

### Git Isolation

All history must be stored in:

```

.history/

```

Never modify:

```

.git

```

---

### Git Commands

All Git operations must use:

```

--git-dir=.history
--work-tree=.

```

Example:

```

git --git-dir=.history --work-tree=. status

```

---

### Snapshot Model

Snapshots are **Git commits** with specific prefixes.

Allowed commit message formats:

```

snapshot: <timestamp>
checkpoint: <message>

```

Example:

```

snapshot: 2026-03-13T15:22:10Z
checkpoint: before physics refactor

```

---

### Watcher Behavior

Filesystem watchers are noisy.

Agents must treat watcher events as **change signals**, not exact file diffs.

The workflow must be:

```

filesystem event
↓
mark project dirty
↓
reset debounce timer
↓
after 10s quiet period
↓
create snapshot

```

---

### Debounce Requirement

Snapshots must only occur after **10 seconds of inactivity**.

Rapid bursts of file events must produce **one snapshot**.

---

### Ignore Rules

Ignored paths must include:

```

.history
.git
node_modules
dist
build
*.tmp
*.swp
*.cache

```

Agents must ensure ignored directories are:

- not watched
- not committed

---

# Safety Rules

### Full Restore

Full restore must warn the user:

```

This will overwrite current files.
Continue? [y/N]

```

---

### File Restore

File restore must:

- only modify the requested file
- leave all other files untouched

---

# Coding Guidelines

### Go Standards

Use:

- idiomatic Go
- clear package boundaries
- minimal global state

Prefer:

```

internal/

```

for implementation packages.

---

### Logging

Watch mode should produce readable output such as:

```

watching project...
change detected
snapshot created: 3 files changed

```

Avoid printing raw Git command output.

---

# When the Agent Is Unsure

If behavior is unclear:

1. consult `ARCHITECTURE.md`
2. check `TEST_PLAN.md`
3. prefer safer behavior
4. avoid destructive operations

---

# Definition of Done

The implementation is complete when:

- watcher creates snapshots
- debounce works
- restore works
- ignore rules function correctly
- CLI commands behave as specified
