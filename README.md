<img src="design/logo/kit/png/dbnyawit-horizontal.png" alt="DBNyawit" width="360">

# DBNyawit

A lightweight, local-first desktop client for MySQL, MariaDB and SQL Server, for Windows and Linux. Go, Wails v2, React and TypeScript. No account, no telemetry, no network traffic except to the servers you connect to.

Status: 1.0.0-rc.2. It works and is tested on Linux. **The Windows build has not been run on real Windows yet**; see [known limitations](docs/known-limitations.md).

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
scripts/package.sh 1.0.0-rc.2
```

## Test

```sh
scripts/fixtures.sh up                              # disposable servers in Docker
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
- [Changelog](CHANGELOG.md)

No licence has been chosen for the source code yet. Licences of the shipped components are in `THIRD_PARTY_LICENSES.txt`, which `scripts/package.sh` generates.
