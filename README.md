<img src="design/logo/kit/png/dbnyawit-horizontal.png" alt="DBNyawit" width="360">

# DBNyawit

Aplikasi desktop ringan buat MySQL, MariaDB, dan SQL Server, di Linux dan Windows. Tanpa akun, tanpa telemetri, dan tampilannya bahasa Indonesia santai. Unduh di halaman **Releases** repository ini, lalu baca [panduan pakainya](docs/user-guide.md).

![Editor SQL DBNyawit dengan hasil query](docs/images/dbnyawit.png)

---

A lightweight, local-first desktop client for MySQL, MariaDB and SQL Server, for Windows and Linux. Go, Wails v2, React and TypeScript. No account, no telemetry, no network traffic except to the servers you connect to, and to GitHub when you ask for updates.

Status: 1.0.0-rc.6. It works and is tested on Linux. **The Windows build has not been run on real Windows yet**; see [known limitations](docs/known-limitations.md).

[PRD.md](PRD.md) is the source of truth for scope. There the product still has its working name, QueryKit.

## Build

Ubuntu 22.04 or 24.04, Go 1.27, Node 22:

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
(cd frontend && npm ci && npm run build)
go build -tags "webkit2_41 production desktop" -trimpath -ldflags "-s -w" -o build/bin/dbnyawit .
```

All release files, written to `dist/`:

```sh
sudo apt install nsis
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
scripts/package.sh 1.0.0-rc.6
```

## Test

```sh
scripts/fixtures.sh up                              # disposable servers in Docker
scripts/fixtures.sh wait && scripts/fixtures.sh seed
go test -race ./internal/...
DBN_INTEGRATION=1 go test -race ./tests/integration
(cd frontend && npm run typecheck && npm run lint && npm test)
(cd tests/e2e && npm install) && scripts/with-keyring.sh scripts/e2e.sh
```

More in [docs/testing.md](docs/testing.md).

## Documents

- [User guide, in Indonesian](docs/user-guide.md), also in the application under View
- [Supported databases](docs/supported-databases.md)
- [Security and privacy](docs/security.md)
- [Known limitations](docs/known-limitations.md)
- [Measurements against the targets](docs/benchmarks.md)
- [Requirement checklist](docs/requirements.md)
- [Architecture](docs/architecture.md) and [decisions](docs/decisions/)
- [Changelog](CHANGELOG.md) and [how to release](docs/releasing.md)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## Licence

[MIT](LICENSE). The shipped components have their own licences, listed in `THIRD_PARTY_LICENSES.txt`, which `scripts/package.sh` generates. The font in `design/logo/work/fonts` is under the SIL Open Font License 1.1. "MySQL", "MariaDB" and "SQL Server" are trademarks of their owners; this project is not affiliated with them.
