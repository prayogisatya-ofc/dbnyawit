#!/usr/bin/env bash
# up [service...] | wait | down | status
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"; f="$root/tests/docker-compose.yml"
case "${1:-up}" in
  up) "$root/scripts/gen-test-certs.sh"; shift || true; docker compose -p dbnyawit-test -f "$f" up -d "$@";;
  wait)
    for c in $(docker compose -p dbnyawit-test -f "$f" ps -q); do
      docker exec "$c" bash -c 'p="${MYSQL_ROOT_PASSWORD:-${MARIADB_ROOT_PASSWORD:-$MSSQL_SA_PASSWORD}}"
        for _ in $(seq 120); do
          for t in mysqladmin mariadb-admin; do command -v $t >/dev/null && $t ping -h127.0.0.1 -uroot -p"$p" >/dev/null 2>&1 && exit; done
          for t in /opt/mssql-tools*/bin/sqlcmd; do [ -x "$t" ] && { "$t" -C -S localhost -U sa -P "$p" -Q "SELECT 1" || "$t" -S localhost -U sa -P "$p" -Q "SELECT 1"; } >/dev/null 2>&1 && exit; done
          sleep 1
        done; exit 1' || { echo "not ready: $c" >&2; exit 1; }
    done; echo "all servers answer";;
  down) docker compose -p dbnyawit-test -f "$f" down -v;;
  status) docker compose -p dbnyawit-test -f "$f" ps -a;;
esac
