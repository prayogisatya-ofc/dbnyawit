# Contributing

Laporan bug dan usulan boleh ditulis dalam bahasa Indonesia atau Inggris.

## Reporting a bug

Open an issue and fill in the form. The version and system are in Settings, under "Salin info diagnostik"; that text contains no passwords, host names or SQL. **Check screenshots for real data before you post them.** For vulnerabilities, see [SECURITY.md](SECURITY.md).

## Changing the code

1. For anything larger than a small fix, open an issue first.
2. Build and test as described in the [README](README.md).
3. Follow the rules in [AGENTS.md](AGENTS.md). They apply to people as well: they protect user data and list the checks to run before a change is done.
4. Add a test that fails without your change, and a line in [CHANGELOG.md](CHANGELOG.md).
5. Open a pull request.

Tests only use the disposable servers in Docker with synthetic data. Never point them at a real server.

Text in the application is informal Indonesian. Code, comments and developer documents are English.

By contributing you agree that your work is released under the [MIT licence](LICENSE).
