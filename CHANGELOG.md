# Changelog

## 1.0.0-rc.1, 2026-12-28

First release candidate.

- Connections to MySQL, MariaDB and SQL Server with verified TLS, SSH tunnels, named instances, groups, environments, and passwords in the system credential store.
- Explorer with lazy loading, search, favourites and recent objects.
- SQL editor with completion, formatting, snippets, scripts with `GO` and `DELIMITER`, cancellation, several result sets, transactions per tab, history and saved queries.
- Table browsing with server-side paging, filters and sorting. Edits are reviewed, saved as one transaction and checked for conflicts.
- Table designer with a SQL preview.
- Export to CSV, JSON, Excel and SQL. Import from CSV, JSON and Excel. SQL files of any size run without opening them.
- Estimated plans, server sessions, and a diagram of declared foreign keys.
- Packages: `.deb` and `.tar.gz` for Linux, installer and `.zip` for Windows, with checksums and licences.

Open before 1.0.0: a run on real Windows, the memory target, and the comparison with DBeaver. See docs/known-limitations.md.
