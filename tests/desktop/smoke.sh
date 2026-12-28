#!/usr/bin/env bash
# Drives the release binary in its real WebKitGTK window with xdotool:
# connect with a password from the keyring, open a table, run SQL, close.
# Run through scripts/with-keyring.sh under a display. Writes screenshots and
# measurements to tests/e2e/out.
set -euo pipefail
cd "$(dirname "$0")/../.."
bin="${1:-build/bin/dbnyawit}"; out=tests/e2e/out; mkdir -p "$out"
data=$(mktemp -d)
DBN_E2E_BIN="${DBN_E2E_BIN:-$PWD/build/bin/dbnyawit-e2e}" node tests/desktop/prepare.cjs "$data"
export DBNYAWIT_DATA_DIR="$data/app"
log() { find "$DBNYAWIT_DATA_DIR" -name '*.log' -exec cat {} +; }
boots() { log | grep -c '"msg":"boot"\|msg=boot' || true; }
start() { local n; n=$(boots); t0=$(date +%s%N); "$bin" >"$out/desktop.log" 2>&1 & pid=$!
  for _ in $(seq 200); do [ "$(boots)" -ge $((n + 2)) ] && break; sleep 0.02; done
  echo $((($(date +%s%N) - t0) / 1000000)); }
tree() { echo "$1"; for c in $(pgrep -P "$1"); do tree "$c"; done; }
pss() { local k=0 v; for p in $(tree "$1"); do v=$(awk '/^Pss:/{print $2}' /proc/"$p"/smaps_rollup 2>/dev/null || echo 0); k=$((k + v)); done; echo $((k / 1024)); }
times=()
for i in $(seq "${STARTS:-10}"); do start >"$out/t"; pid=$(pgrep -n -x "$(basename "$bin" | cut -c1-15)"); times+=("$(cat "$out/t")"); [ "$i" = "${STARTS:-10}" ] || { kill -TERM "$pid"; while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done; }; done
rm -f "$out/t"; echo "startup ms (process start to running interface): $(printf '%s\n' "${times[@]}" | sort -n | tr '\n' ' ')"
win=$(xdotool search --sync --name '^DBNyawit$' | tail -1); sleep 2
at() { xdotool mousemove --window "$win" "$1" "$2"; }
echo "idle memory, PSS of the process tree: $(sleep 5; pss "$pid") MiB"
at 60 92; xdotool click --repeat 2 --delay 60 1; sleep 2.5
import -window "$win" "$out/desktop-1-connected.png"
xdotool key ctrl+n; sleep 0.7
xdotool type --delay 8 "SELECT id, name, email FROM nyawit_shop.customers LIMIT 300"; xdotool key ctrl+Return; sleep 1.5
import -window "$win" "$out/desktop-2-query.png"
echo "memory after a query: $(pss "$pid") MiB"
xdotool key ctrl+w; sleep 1
import -window "$win" "$out/desktop-3-unsaved.png"
xdotool windowsize --sync "$win" 1111 777
kill -TERM "$pid"; for _ in $(seq 40); do kill -0 "$pid" 2>/dev/null || { echo "closed cleanly"; closed=1; break; }; sleep 0.1; done
[ -n "${closed:-}" ] || { echo "did not exit on SIGTERM"; kill -9 "$pid"; exit 1; }
start >/dev/null; pid=$(pgrep -n -x "$(basename "$bin" | cut -c1-15)")
size=$(xdotool getwindowgeometry "$(xdotool search --sync --name '^DBNyawit$' | tail -1)" | awk '/Geometry/{print $2}')
kill -TERM "$pid"; [ "$size" = 1111x777 ] && echo "window size restored" || { echo "window size is $size"; exit 1; }
