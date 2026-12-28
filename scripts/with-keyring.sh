#!/usr/bin/env bash
# Runs a command in a private D-Bus session with an unlocked, throwaway keyring.
set -euo pipefail
exec dbus-run-session -- bash -c '
  home=$(mktemp -d); export XDG_DATA_HOME=$home
  printf "test" | gnome-keyring-daemon --unlock --components=secrets >/dev/null
  "$@"' _ "$@"
