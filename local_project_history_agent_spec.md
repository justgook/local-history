# Local Project History Tool --- Full Agent Implementation Specification

## Overview

You are tasked with implementing a **local project history system**
similar to editor "local history", but operating at the **project
level**.

The tool will automatically create **snapshots of a project directory**
whenever files change.

Snapshots are stored using **Git as the storage engine**, but inside a
separate directory (`.history`) so it does not interfere with the user's
main Git repository.

The tool will:

-   monitor filesystem changes
-   debounce change events
-   automatically create commits representing snapshots
-   allow the user to view, diff, and restore snapshots

The project should be implemented as a **Go CLI application**.

------------------------------------------------------------------------

# Core Concept

The tool provides **automatic snapshot history** for a project.

It monitors filesystem changes and creates snapshots after a period of
inactivity.

Snapshots are implemented as **Git commits stored in a hidden
repository**.

However:

-   This tool is **not a replacement for Git**
-   It does **not interfere with `.git`**
-   It stores its own repository in `.history`

Example:

project/ ├─ main.go ├─ README.md ├─ src/ ├─ .history/

Snapshots allow users to:

-   inspect history
-   diff snapshots
-   restore project state

------------------------------------------------------------------------

# Target User Workflow

User runs:

history init\
history watch

Then works normally.

Snapshots are created automatically.

User can later run:

history log\
history diff\
history restore

This behaves like a **project time machine**.

------------------------------------------------------------------------

# Technical Requirements

Language: **Go**

Must run on:

-   Linux
-   macOS
-   Windows

Libraries recommended:

-   fsnotify
-   cobra (optional)

Git access:

Option A (recommended initially): system git CLI\
Option B: go-git library

Start with **system git** for simplicity.

------------------------------------------------------------------------

# Important Constraints

The tool must:

1.  Never modify `.git`
2.  Never snapshot `.history`
3.  Avoid excessive commits
4.  Avoid empty commits
5.  Be resilient to noisy filesystem events

Filesystem watchers produce many duplicate events.\
Your implementation must handle this correctly.

------------------------------------------------------------------------

# Architecture Overview

Core components:

CLI\
Watcher\
Debounce system\
Snapshot engine\
Git wrapper\
Ignore filter

Suggested structure:

cmd/ root.go init.go watch.go snapshot.go checkpoint.go log.go show.go
diff.go restore.go

internal/ watcher/ snapshot/ git/ ignore/ debounce/

main.go

------------------------------------------------------------------------

# Phase 1 --- CLI Skeleton

Implement commands:

history init\
history watch\
history snapshot\
history checkpoint `<message>`{=html}\
history log\
history show `<commit>`{=html}\
history diff\
history restore

Requirements:

-   commands parse correctly
-   help output works
-   errors are readable

Validation:

history --help\
history init

Expected:

CLI runs correctly.

------------------------------------------------------------------------

# Phase 2 --- Initialize History Repository

Command:

history init

Behavior:

Create `.history` directory.

Initialize Git repository inside it.

Equivalent command:

git --git-dir=.history --work-tree=. init

Validation:

.history/\
.history/objects/\
.history/refs/

------------------------------------------------------------------------

# Phase 3 --- Git Wrapper Layer

Create internal package:

internal/git

Responsibilities:

InitRepo()\
AddAll()\
HasChanges()\
CommitSnapshot()\
CommitCheckpoint()\
Log()\
Diff()\
Checkout()

All Git commands must use:

--git-dir=.history\
--work-tree=.

------------------------------------------------------------------------

# Phase 4 --- Manual Snapshot Command

Command:

history snapshot

Behavior:

1.  stage files
2.  check if changes exist
3.  create commit

Commit message format:

snapshot: `<ISO timestamp>`{=html}

Example:

snapshot: 2026-03-13T12:34:01Z

Validation:

Modify file → run snapshot → verify commit.

------------------------------------------------------------------------

# Phase 5 --- Filesystem Watcher

Create package:

internal/watcher

Use:

github.com/fsnotify/fsnotify

Requirements:

Watch entire project recursively.

Detect events:

Write\
Create\
Rename\
Remove

Ignore directories:

.history\
.git\
node_modules\
dist\
build

Events should **not immediately trigger commits**.

Instead they mark the project as dirty.

------------------------------------------------------------------------

# Phase 6 --- Debounce System

Goal:

Prevent too many commits.

Logic:

on filesystem event: mark dirty reset timer

if timer reaches 10s: snapshot

Timer resets on each event.

Only commit after **10 seconds of inactivity**.

Validation:

Edit files rapidly → only one snapshot.

------------------------------------------------------------------------

# Phase 7 --- Ignore Filter

Create package:

internal/ignore

Initial ignore list:

.history\
.git\
node_modules\
build\
dist\
*.tmp\
*.swp\
\*.cache

Future versions may support `.historyignore`.

Validation:

Ignored files never appear in commits.

------------------------------------------------------------------------

# Phase 8 --- Prevent Empty Commits

Before committing:

git status --porcelain

If empty → skip commit.

Validation:

Run snapshot twice → only one commit created.

------------------------------------------------------------------------

# Phase 9 --- Log Command

Command:

history log

Show commit list.

Format:

`<hash>`{=html} `<timestamp>`{=html} `<message>`{=html}

Use git log internally.

Validation:

Snapshots appear in output.

------------------------------------------------------------------------

# Phase 10 --- Diff Command

Command:

history diff

Usage:

history diff `<commit1>`{=html} `<commit2>`{=html}\
history diff `<commit>`{=html}

If only one commit is given:

Compare snapshot with current working directory.

------------------------------------------------------------------------

# Phase 11 --- Restore Command

Command:

history restore `<commit>`{=html}

Behavior:

Restore working tree.

Before restoring:

Display warning:

This will overwrite current files. Continue? \[y/N\]

------------------------------------------------------------------------

# Phase 12 --- Watch Mode

Command:

history watch

Behavior:

1.  start watcher
2.  listen for events
3.  debounce
4.  snapshot

Example output:

watching project...\
change detected\
snapshot created (4 files)

Must run indefinitely.

------------------------------------------------------------------------

# Critical Improvements

## Improvement 1 --- Manual Checkpoints

Command:

history checkpoint `<message>`{=html}

Behavior:

-   stage all non-ignored files
-   create immediate commit

Commit message format:

checkpoint: `<message>`{=html}

Examples:

history checkpoint "before refactor"\
history checkpoint "map generation stable"

Validation:

history checkpoint "before refactor"\
history log

Expected:

Readable named checkpoint appears.

------------------------------------------------------------------------

## Improvement 2 --- Snapshot Metadata

Command:

history show `<commit>`{=html}

Display:

commit hash\
timestamp\
commit message\
changed files\
summary statistics

Example output:

commit: abc1234\
time: 2026-03-13T14:22:10Z\
type: snapshot

changed files:

main.go\
internal/watcher/watch.go\
README.md

Implementation may use:

git show --stat --name-only

------------------------------------------------------------------------

## Improvement 3 --- File-Level Restore

Support both:

history restore `<commit>`{=html}\
history restore `<commit>`{=html} --file path/to/file

Behavior:

Full restore: restore entire working tree

File restore: restore only selected file

Example:

history restore abc123 --file internal/watcher/watch.go

Validation:

Change multiple files → restore one → confirm only that file changes.

------------------------------------------------------------------------

# Additional Behavior Rules

Use commit prefixes:

snapshot: `<timestamp>`{=html}\
checkpoint: `<message>`{=html}

Example:

snapshot: 2026-03-13T14:20:01Z\
checkpoint: before renderer cleanup

Watch mode should print why snapshot occurred.

Example:

change detected\
snapshot created: 4 files

Before restore:

Warn if unsaved changes exist.

Example:

Warning: current project contains unsnapshotted changes. Continue?

------------------------------------------------------------------------

# Validation Scenarios

Test 1 --- Basic Snapshot

history init\
history snapshot

Expect commit.

Test 2 --- Automatic Snapshot

history watch\
edit file\
wait 10s

Expect snapshot.

Test 3 --- Debounce

Edit file repeatedly.\
Expect **single commit**.

Test 4 --- Restore

history restore `<commit>`{=html}

Files revert correctly.

Test 5 --- Ignore Rules

Modify ignored directory.\
Expect no commits.

------------------------------------------------------------------------

# Completion Criteria

The project is complete when:

-   watcher creates snapshots automatically
-   debounce logic works reliably
-   commits stored in `.history`
-   history browsing works
-   restore operations function safely
-   CLI works across Linux/macOS/Windows

The tool should behave as a **lightweight project time machine**.

------------------------------------------------------------------------

# Future Improvements (Optional)

Possible extensions:

-   snapshot pruning policies
-   `.historyignore`
-   snapshot tagging
-   GUI viewer
-   compression and repository cleanup
