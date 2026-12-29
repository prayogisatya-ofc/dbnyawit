# Architecture

```text
React (frontend/src)
  features/*     windows, grid, editor
  app/actions    what a user can do
  stores         state (Zustand)
  bindings/api   typed calls and events
        |  Wails bridge: JSON calls, job events
internal/app     facade, confirmations, dialogs
        |
        +-- connection   pools, TLS, write protection   -- sshtunnel, credentials
        +-- execution    jobs, pinned sessions, result memory
        +-- metadata     cached catalog
        +-- tabledata, rowedit, designer, compose   generated SQL
        +-- transfer     export, import, script files
        +-- admin        sessions, plans, object search
        +-- workspace, sqlfile, logging    local files
        |
internal/adapter/{mysql,mssql}   every engine difference
internal/sqlscript               lexer, splitter, risk classification
```

## Path of a query

1. The interface sends the tab, the profile, the text and the selection.
2. `sqlscript` finds the statements. Text with unclear boundaries is refused.
3. The write protection of the profile is checked against the classification. Destructive statements return a review with a token that is valid for exactly this text and target.
4. A job runs on the connection that belongs to the tab. Rows are kept in the backend, at most 32 MiB per job and 128 MiB in total.
5. The interface asks for pages of rows as the grid scrolls. Cells above 4 KiB arrive shortened; the viewer fetches the rest.

## Job states

`queued`, `running`, `streaming`, then one of `completed`, `failed`, `cancelled` or `unknown-outcome`. The last one is used when the connection broke during a statement that may have written.

## Values

`domain.Cell` is `null`, a string, or an object with a preview and the full length. Numbers and dates stay in the form the server or driver gave. The grid never converts them.
