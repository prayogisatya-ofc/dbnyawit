#!/usr/bin/env bash
# up [service...] | wait | seed | down | status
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
  seed) # a small shop, a table of a million rows and 1,000 empty tables
    cd "$root"; go build -o build/bin/dbn-seed ./cmd/dbn-seed; export DBN_PASSWORD="${DBN_TEST_PASSWORD:-Nyawit_Test1}"
    build/bin/dbn-seed -engine mysql -port 13384 -rows 1000000 -tables 1000 & a=$!
    build/bin/dbn-seed -engine sqlserver -port 14322 -rows 1000000 -tables 1000 & b=$!
    wait $a; wait $b;;
  down) docker compose -p dbnyawit-test -f "$f" down -v;;
  status) docker compose -p dbnyawit-test -f "$f" ps -a;;
esac
