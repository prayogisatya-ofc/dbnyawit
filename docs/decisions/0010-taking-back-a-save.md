# 0010 Taking back a save

Date: 2026-12-29. Status: accepted. Extends DAT-08.

The owner asked for an undo of changes saved in the table view.

- During the save, in the same transaction and under row locks, the server's own rows are read before and after each change. The undo is built from those, not from what the grid shows, so values set by defaults, triggers and conversions are right.
- An undo is an ordinary save: the same review, token, read-only guard, transaction, row count check and conflict check. A row that differs from what the save left behind is refused, and then nothing is changed.
- If a change cannot be taken back exactly, the save still goes on and its result says why there is no undo. An earlier undo of that table is dropped too, because it would skip the newer save.
- An undo runs at most once. After an unknown outcome it is dropped, never retried.
- Old values are row data, so they are never written to disk or to a log. They live in memory, limited in size, and belong to one server: a profile pointed at another host cannot use them.
- Deletes by foreign keys and work done by triggers in other tables are not followed. The review names the tables.

Alternatives: temporal tables or binary logs need rights and settings on the server that most users do not have.
