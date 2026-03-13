# TEST_PLAN.md

## Purpose

This document defines validation scenarios for the local project history tool.

The goal is to verify correctness, safety, and usability of:

- Git-backed snapshots
- watcher behavior
- debounce behavior
- ignore handling
- restore flows

---

## Test Environment

Run tests in a temporary directory.

Recommended setup:
- clean folder
- Git installed and available in PATH
- built `history` binary

Use fresh directories for destructive tests.

---

## Smoke Tests

### Smoke 1 — CLI starts

Run:

```bash
history --help
```

Expect:
- exit success
- command list shown

---

### Smoke 2 — Init creates repository

Run:

```bash
mkdir proj
cd proj
history init
```

Expect:
- `.history/` exists
- Git metadata created inside `.history`

---

## Manual Snapshot Tests

### Test 1 — Snapshot after file creation

Steps:

```bash
mkdir proj
cd proj
history init
echo hello > a.txt
history snapshot
history log
```

Expect:
- one snapshot commit exists
- commit message starts with `snapshot:`

---

### Test 2 — No empty snapshot

Steps:

```bash
history init
history snapshot
history snapshot
history log
```

Expect:
- no duplicate empty commit created

---

### Test 3 — Snapshot after file modification

Steps:

```bash
echo one > a.txt
history snapshot
echo two > a.txt
history snapshot
history log
```

Expect:
- two meaningful commits
- diff shows content change

---

## Checkpoint Tests

### Test 4 — Named checkpoint

Steps:

```bash
history init
echo hello > app.go
history checkpoint "before refactor"
history log
```

Expect:
- commit message includes `checkpoint: before refactor`

---

## Show/Diff Tests

### Test 5 — Show snapshot metadata

Steps:
1. create file
2. snapshot
3. run `history log`
4. choose commit
5. run `history show <commit>`

Expect:
- hash shown
- message shown
- changed file listed

---

### Test 6 — Diff between two commits

Steps:
1. snapshot file version 1
2. modify file
3. snapshot file version 2
4. run `history diff <old> <new>`

Expect:
- textual diff includes changed lines

---

### Test 7 — Diff snapshot vs working tree

Steps:
1. snapshot current file
2. modify file without snapshot
3. run `history diff <commit>`

Expect:
- diff compares snapshot to current working state

---

## Restore Tests

### Test 8 — Full restore

Steps:
1. create file with content `one`
2. snapshot
3. change file to `two`
4. restore older snapshot

Expect:
- file content becomes `one`

---

### Test 9 — File-level restore

Steps:
1. create `a.txt` and `b.txt`
2. snapshot
3. modify both
4. restore only `a.txt` from old snapshot

Expect:
- `a.txt` restored
- `b.txt` unchanged

---

### Test 10 — Full restore warning

Steps:
1. create unsnapshotted edits
2. run full restore

Expect:
- clear confirmation prompt before overwrite

---

## Ignore Tests

### Test 11 — Ignore `.history`

Steps:
1. run watch mode
2. verify `.history` updates do not trigger infinite commits

Expect:
- no recursive snapshot loop

---

### Test 12 — Ignore `.git`

Steps:
1. create `.git` directory or use project already containing one
2. modify files in `.git`

Expect:
- no snapshot triggered by `.git` internals

---

### Test 13 — Ignore build outputs

Steps:
1. create files in `build/` or `dist/`
2. snapshot

Expect:
- ignored files not included in commit

---

### Test 14 — Ignore glob patterns

Steps:
1. create `file.tmp`, `swap.swp`
2. snapshot

Expect:
- ignored files excluded

---

## Watcher Tests

### Test 15 — Auto snapshot after single edit

Steps:
1. `history init`
2. `history watch`
3. edit a file once
4. wait >10 seconds

Expect:
- exactly one snapshot created

---

### Test 16 — Debounce multiple rapid edits

Steps:
1. start watch mode
2. save same file many times in quick succession
3. wait >10 seconds

Expect:
- one snapshot only

---

### Test 17 — Watch newly created directory

Steps:
1. start watch mode
2. create new subdirectory
3. add file inside it
4. wait >10 seconds

Expect:
- change detected and snapshot created

---

### Test 18 — Rename handling

Steps:
1. snapshot file
2. rename file
3. wait for auto snapshot or run manual snapshot

Expect:
- rename/delete-add captured correctly

---

### Test 19 — Delete handling

Steps:
1. snapshot file
2. delete file
3. snapshot

Expect:
- deletion recorded in history

---

## Stability Tests

### Test 20 — Editor temp-file save pattern

Use an editor known to save via temp file rename, or simulate:
1. write temp file
2. rename over target
3. wait for debounce

Expect:
- one stable snapshot
- final file state recorded

---

### Test 21 — Many file changes at once

Steps:
1. modify many files quickly
2. wait for debounce

Expect:
- one snapshot containing all settled changes

---

## Cross-Platform Checks

### Test 22 — Windows path handling

Verify:
- restore file paths work with nested files
- no incorrect path separator assumptions

### Test 23 — macOS/Linux recursive watch behavior

Verify:
- nested directories watched
- ignored paths skipped consistently

---

## Acceptance Criteria

The build is acceptable when all of the following are true:

- snapshots are created correctly
- empty commits are skipped
- watch mode does not create snapshot storms
- `.history` is never self-tracked
- restore works for full project and single file
- ignore rules behave correctly
- output is understandable to a developer
