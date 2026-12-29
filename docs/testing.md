# Testing

| Layer | Command | Last result, 2026-12-28 |
| --- | --- | --- |
| Go unit tests with the race detector | `go test -race ./internal/...` | Pass |
| Integration on nine servers | `DBN_INTEGRATION=1 go test ./tests/integration` | Pass; also with `-race` before the last dependency update |
| Frontend unit tests, types, lint | `npm test`, `npm run typecheck`, `npm run lint` in `frontend` | Pass |
| Browser tests on MySQL 8.4 and SQL Server 2022 | `scripts/with-keyring.sh scripts/e2e.sh` | 67 of 67 |
| Release binary on a virtual display | `scripts/with-keyring.sh tests/desktop/smoke.sh` | Pass |
| Package on clean Ubuntu 22.04 and 24.04 | `tests/desktop/install.sh` in a container | Pass: install, start, close, remove |
| Windows build under Wine 9 | See below | Unit tests, installer and uninstaller pass; the window needs WebView2 |

The browser tests drive the real backend through the Wails development server in Chromium. Only the native file dialogs are replaced, in the build with the `e2e` tag. The smoke test uses the real window with WebKitGTK.

`scripts/fixtures.sh up` starts the servers on ports of the local machine, with a synthetic password and data. `scripts/fixtures.sh down` removes them.

## Package test

```sh
docker run --rm -v "$PWD/dist:/dist:ro" -v "$PWD/tests/desktop/install.sh:/t.sh:ro" \
  ubuntu:22.04 bash /t.sh /dist/dbnyawit_1.0.0-rc.4_amd64.deb
```

## To do on real Windows

1. Compare the installer with `SHA256SUMS` and install it on Windows 10 and Windows 11.
2. Connect with a saved password, close the application, open it again and connect without typing the password.
3. Open, change and save a SQL file. Export a table and open it in Excel.
4. Copy cells and paste them into another program.
5. Look at the window at 100, 150 and 200 percent scaling.
6. Uninstall. Check that `%AppData%\DBNyawit` is still there.
