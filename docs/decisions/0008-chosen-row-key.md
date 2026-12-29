# 0008 Row key chosen by the user

Date: 2026-12-29. Status: accepted. Extends DAT-09.

DAT-09 makes tables without a stable row identity read-only by default. They still are, until the user names the columns that tell the rows apart. The owner asked for this.

- The choice lives in the memory of the interface (`rowKeys`). It is never saved and never becomes DDL. A primary key or unique key of the table always wins.
- Nothing proves a chosen key unique, so the server decides at save time. In the transaction, a locked query counts the rows with this key. More than one: `key-not-unique`, and the whole batch is rolled back.
- The same query compares every other column that can be compared exactly. A difference is a `conflict`, as with a real key.
- The statement itself also gets `LIMIT 1` or `TOP (1)`.
- Text keys are compared by the column's collation and byte by byte, so `a` does not find `A`. NULL is matched with `IS NULL`.
- Floats, JSON, XML and spatial types cannot be part of a key (`Column.matchable`), and neither can a value that the grid shortened.

Cost: without an index each saved row reads the whole table and may lock it for that time. The user guide says so.
