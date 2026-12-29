#!/usr/bin/env bash
# Builds the release files into dist/: .deb and .tar.gz for Linux x64,
# installer and .zip for Windows x64, licences and checksums.
# Needs Go, Node, GTK 3 and WebKitGTK 4.1 headers; for Windows also makensis
# and the Wails CLI (go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2).
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(node -p "require('./wails.json').info.productVersion")
label="${1:-$version}"   # for example 1.0.0-rc.6
ld="-s -w -X dbnyawit/internal/app.Version=$label"
out=dist; rm -rf "$out"; mkdir -p "$out"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
(cd frontend && { [ -d node_modules ] || npm ci; } && npm run build)
node scripts/licenses.cjs "$out/THIRD_PARTY_LICENSES.txt"

go build -tags "webkit2_41 production desktop" -trimpath -ldflags "$ld" -o build/bin/dbnyawit .
r="$work/deb"
install -Dm755 build/bin/dbnyawit "$r/usr/bin/dbnyawit"
for s in 16 24 32 48 64 128 256 512; do install -Dm644 build/linux/icons/$s.png "$r/usr/share/icons/hicolor/${s}x$s/apps/dbnyawit.png"; done
install -Dm644 build/linux/dbnyawit.desktop "$r/usr/share/applications/dbnyawit.desktop"
mkdir -p "$r/usr/share/doc/dbnyawit"; { cat LICENSE; echo; cat "$out/THIRD_PARTY_LICENSES.txt"; } > "$r/usr/share/doc/dbnyawit/copyright"
install -Dm644 docs/user-guide.md "$r/usr/share/doc/dbnyawit/user-guide.md"
mkdir -p "$r/DEBIAN"
cat > "$r/DEBIAN/control" <<C
Package: dbnyawit
Version: $(sed "s/-/~/" <<<"$label")
Architecture: amd64
Maintainer: DBNyawit <noreply@localhost>
Section: database
Priority: optional
Installed-Size: $(du -sk "$r/usr" | cut -f1)
Depends: libc6 (>= 2.34), libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0
Recommends: gnome-keyring | kwalletmanager
Description: Client ringan untuk MySQL, MariaDB, dan SQL Server
 Aplikasi desktop dengan editor SQL, pengubah isi tabel, perancang tabel,
 serta import dan export. Data tetap di komputer sendiri, tanpa telemetri.
C
dpkg-deb --root-owner-group --build "$r" "$out/dbnyawit_${label}_amd64.deb" >/dev/null
t="$work/dbnyawit-$label"; mkdir "$t"
cp build/bin/dbnyawit build/linux/dbnyawit.desktop build/appicon.png LICENSE docs/user-guide.md "$out/THIRD_PARTY_LICENSES.txt" "$t"
tar -C "$work" --owner=0 --group=0 -czf "$out/dbnyawit-$label-linux-x64.tar.gz" "dbnyawit-$label"

if command -v wails >/dev/null && command -v makensis >/dev/null; then
  wails build -platform windows/amd64 -nsis -webview2 embed -skipbindings -s -m -trimpath -ldflags "-X dbnyawit/internal/app.Version=$label" >"$work/log" || { cat "$work/log"; exit 1; }
  rm -rf frontend/wailsjs
  mv build/bin/DBNyawit-amd64-installer.exe "$out/dbnyawit-$label-windows-x64-installer.exe"
  z="$work/win"; mkdir "$z"; cp build/bin/dbnyawit.exe LICENSE docs/user-guide.md "$out/THIRD_PARTY_LICENSES.txt" "$z"
  python3 -c 'import shutil,sys; shutil.make_archive(sys.argv[1],"zip",sys.argv[2])' "$out/dbnyawit-$label-windows-x64-portable" "$z"
else
  echo "wails or makensis is missing: Windows files were not built" >&2
fi
(cd "$out" && sha256sum -- * > SHA256SUMS && cat SHA256SUMS && ls -l)
