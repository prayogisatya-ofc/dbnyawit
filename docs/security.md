# Security and privacy

## What is stored, and where

| Data | Place |
| --- | --- |
| Passwords, SSH passwords and key passphrases | System credential store, only if you choose to save them |
| Connection profiles without secrets, settings, history, saved queries | SQLite file in the data folder, readable by your user only |
| Trusted SSH host keys | Text file in the data folder |
| Log: events, codes, durations | `dbnyawit.log` in the data folder; at most two files of about 2 MiB |

The data folder is `~/.config/DBNyawit` on Linux and `%AppData%\DBNyawit` on Windows. The variable `DBNYAWIT_DATA_DIR` moves it.

Without a credential store, passwords are asked for each session. There is no fallback to a file. SQL text enters the history only if you turn that on, and is then stored unencrypted. Reopening tabs is also off by default and stores the text of unsaved tabs.

## Connections

- TLS is on and the certificate and host name are checked by default. A failure is reported, never bypassed. Weaker settings apply to one profile and show a warning.
- SSH: the first connection shows the fingerprint and waits for your decision. A changed key is refused.
- Production profiles start read-only. Statements that write, and statements that cannot be classified, are refused in the backend before they are sent. Unlocking needs the name typed, lasts 15 minutes and does not survive a restart.
- A job keeps the connection, database and session it was started with.

## Updates

- `Cek pembaruan…` asks `api.github.com` for the list of releases, and only when you choose it. Nothing about the computer, its version or its databases is sent. GitHub sees the IP address.
- The application downloads and installs nothing itself. It opens a page or file under `github.com/prayogisatya-ofc/dbnyawit/releases` in the browser; no other address can be opened.
- The packages are not signed. `SHA256SUMS` on the release page finds a damaged download, but does not protect against a changed release.

## Data

- Every value the application adds to SQL is a parameter. Identifiers are quoted per engine.
- Database text is shown as text. The interface has a content security policy and loads nothing from the internet.
- Text that a spreadsheet could run as a formula is made harmless in CSV files unless you turn that off.
- Exports are written to a temporary file and renamed when complete.
- Failed or interrupted writes are never repeated. If the outcome is unknown, the application says so.

## Checks on this version

- `npm audit`: no known vulnerabilities, 2026-12-28.
- `govulncheck`, for Linux and Windows: no known vulnerabilities, with the database of 2026-12-16. An earlier scan found two in `golang.org/x/net` 0.60.0; that library is now 0.65.0.
- Browser tests search the data folder, including the log, for the password, and check profile exports and diagnostics for secrets and host names.
- No independent security review has taken place.

If `vuln.go.dev` is not reachable, build the database from its source repository:

```sh
git clone --depth 1 https://github.com/golang/vulndb && cd vulndb
go run ./cmd/indexdb -vulns data/osv -out /tmp/vulndb
govulncheck -db file:///tmp/vulndb -tags "webkit2_41 production desktop" ./...
```
