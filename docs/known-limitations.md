# Known limitations of 1.0.0-rc.6

## Not verified

- **Windows.** The installer, the uninstaller and the Go unit tests ran under Wine 9, including the credential store. The window itself did not open there, because Wine has no WebView2. Nothing ran on Windows 10 or 11. Dialogs, clipboard, scaling, fonts and the WebView2 installation are therefore untested.
- **SQL Server 2014 and 2016.** No Linux images exist, and no authorized server was available. The code avoids newer functions, but this is not evidence.
- **A real SQL Server Browser.** Named instances were tested with a stand-in that answers the browser protocol.
- **Real graphics hardware, high-DPI screens and Wayland.** All desktop runs used a virtual X display without a GPU.
- **DBeaver comparison.** Not measured; see benchmarks.md.

## Targets not met

- Idle memory is about 245 MiB on Linux; the target was 150 MiB. About half is in WebKitGTK's helper processes; benchmarks.md has the details.
- Typing in a 1 MiB SQL file: 66 to 82 ms at the 95th percentile; the target was 50 ms. Files of 100 KiB are at the limit, 44 to 51 ms.

## Not built

- Switching the interface language (WSP-08). The interface and the user guide are Indonesian only. Messages that come from a database server keep the language of that server.
- Windows, Entra ID and Kerberos login for SQL Server (part of CON-10). Only SQL Server authentication works.
- Sequences in the explorer (part of EXP-06).
- Actual execution plans (part of SQL-15). Only estimated plans, which do not run the query.
- Schema comparison, transfer between connections, and backup and restore. The PRD places these after 1.0.

## Behaviour to know

- "Urungkan" covers saves made in the table view, not SQL or imports. The old values are kept in memory only: up to 100 saves and 64 MiB, and 16 MiB for one save. Rows that a foreign key or trigger changed in other tables do not come back; the review says so.
- An undone delete puts the row back with its old key. Values that the server fills in itself, such as computed columns and `rowversion`, are new.
- The query builder joins tables of one server, also across its databases. It cannot join two connections.
- The query builder writes `SELECT` with equality joins, filters combined with `AND`, and totals. Anything beyond that is written in the editor.
- A picture for a chat holds at most 50 rows and 12 columns, and long values are shortened with an ellipsis.
- MySQL and MariaDB commit every DDL statement. If a designer change of several statements fails halfway, the first statements stay in effect.
- Read-only mode reduces accidents. It does not replace database permissions: a function called in a SELECT can write.
- The files are not signed, so Windows SmartScreen will warn.
- SQL export leaves out triggers, users and permissions. It is not a backup.
- Numbers with more than 15 digits become text in Excel and JSON files, so that they are not rounded.
- The editor opens files up to 20 MiB. Larger files can be run with "Run SQL file".
