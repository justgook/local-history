# Watcher Patterns

Filesystem watchers generate many duplicate events.

Example events when saving a file:

write
chmod
rename
create temp file
replace original file

Do not treat events as exact file changes.

Instead treat them as **signals that something changed**.

Correct approach:

1. receive event
2. mark project dirty
3. reset debounce timer

When timer expires:

create snapshot.

This prevents snapshot storms.

