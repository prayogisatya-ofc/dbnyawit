# 4. Hand-written bindings and grid

Accepted.

- `frontend/src/bindings/api.ts` is written by hand. The Wails generator turns union types and `Cell` into classes with loose types. A test compares the names and the number of arguments with the Go methods.
- The grid uses TanStack Virtual but not TanStack Table, which the PRD proposed. Sorting, filtering and paging happen on the server, so the table library would add code without doing any work.
