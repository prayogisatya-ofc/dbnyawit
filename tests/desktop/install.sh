#!/usr/bin/env bash
# Runs inside a clean Ubuntu container: installs the package given as $1,
# starts it, waits for the interface, closes it and removes the package.
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq --no-install-recommends xvfb xdotool dbus-x11 >/dev/null 2>&1
apt-get install -y -qq --no-install-recommends "$1" >/dev/null 2>&1
. /etc/os-release; echo "$PRETTY_NAME, WebKitGTK $(dpkg-query -W -f '${Version}' libwebkit2gtk-4.1-0)"
useradd -m tester
su tester -c 'cd; export WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 DBNYAWIT_DATA_DIR=$HOME/data
  dbus-run-session xvfb-run -a sh -c "dbnyawit & p=\$!; for i in \$(seq 100); do [ \$(cat data/*.log data/*/*.log 2>/dev/null | grep -c boot) -ge 2 ] && break; sleep 0.1; done; xdotool search --name \"^DBNyawit\$\" >/dev/null && echo window shown; kill -TERM \$p; wait \$p; echo exit code \$?"
  cat data/*.log data/*/*.log 2>/dev/null | cut -c1-200 | tail -5'
apt-get remove -y -qq dbnyawit >/dev/null 2>&1; [ ! -e /usr/bin/dbnyawit ] && echo removed
