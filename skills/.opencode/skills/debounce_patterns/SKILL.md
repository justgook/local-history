# Debounce Pattern

Debounce collapses bursts of events into one action.

Pseudo code:
```
onEvent():
    dirty = true
    reset timer

onTimer():
    if dirty:
        snapshot()
        dirty = false
```

Typical debounce duration:

```
10 seconds
```

Shorter times risk committing incomplete editor writes.
