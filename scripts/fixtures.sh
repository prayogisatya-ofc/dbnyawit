#!/usr/bin/env bash
# up [service...] | down | status
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"; f="$root/tests/docker-compose.yml"
case "${1:-up}" in
  up) "$root/scripts/gen-test-certs.sh"; shift || true; docker compose -p dbnyawit-test -f "$f" up -d "$@";;
  down) docker compose -p dbnyawit-test -f "$f" down -v;;
  status) docker compose -p dbnyawit-test -f "$f" ps -a;;
esac
