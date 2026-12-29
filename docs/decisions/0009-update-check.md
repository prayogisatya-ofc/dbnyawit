# 0009 Update check on request, without a self-updater

Date: 2026-12-29. Status: accepted.

The owner wants users to be able to update. The PRD places a validated auto-update after 1.0 and forbids traffic that the core application does not need (SEC-01).

- The check runs only when the user chooses it. There is no check at start and no reminder.
- `internal/update` reads the public list of releases on GitHub. A copy with a final version is offered final versions only; a candidate is offered both.
- The browser downloads and the user installs. The addresses are built from fixed text and a tag that matches the version format, not taken from the answer.
- An application that replaces itself needs signed packages, and on Linux root rights. There is no signing key yet, so this is not built.

The check needs a public repository and at least one published release. Without them the user sees that the list cannot be read, or that the version is current.
