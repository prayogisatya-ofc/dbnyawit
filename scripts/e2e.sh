#!/usr/bin/env bash
# Builds the e2e variant and runs the browser tests in parallel. Needs the
# seeded fixtures: scripts/fixtures.sh up mysql84 mssql2022
set -euo pipefail
cd "$(dirname "$0")/.."
bin="${DBN_E2E_BIN:-$PWD/build/bin/dbnyawit-e2e}"
if [ -z "${DBN_E2E_SKIP_BUILD:-}" ]; then
  (cd frontend && npx vite build --logLevel warn)
  go build -tags "webkit2_41 dev e2e" -o "$bin" .
fi
if [ -z "${DBN_E2E_SKIP_SEED:-}" ]; then
  export DBN_PASSWORD="${DBN_TEST_PASSWORD:-Nyawit_Test1}"
  go build -o build/bin/dbn-seed ./cmd/dbn-seed
  build/bin/dbn-seed -engine mysql -port 13384 & a=$!
  build/bin/dbn-seed -engine sqlserver -port 14322 & b=$!
  wait $a; wait $b
fi
export DBN_E2E_BIN="$bin"
cd tests/e2e
run=(node --test --test-concurrency=3 --test-reporter="${REPORTER:-spec}" "$@")
if [ -n "${DISPLAY:-}" ]; then "${run[@]}"; else xvfb-run -a "${run[@]}"; fi
