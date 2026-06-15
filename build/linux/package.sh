#!/usr/bin/env bash
# Package the built Linux binary (build/bin/devnulll) into a .deb and a portable
# .tar.gz for distribution on the landing page. Run AFTER `wails build -platform
# linux/amd64`. Produces artifacts in build/bin/.
#
# The .deb declares webkit2gtk-4.1 / gtk-3 deps so apt resolves them on
# Debian 12+ / Ubuntu 22.04+. The .tar.gz is a portable fallback (assumes the
# webkit runtime is already present; the README notes the apt package).
set -euo pipefail

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO"

BIN="build/bin/devnulll"
[ -x "$BIN" ] || { echo "ERROR: $BIN not found — run wails build first" >&2; exit 1; }

VERSION="$(grep productVersion wails.json | sed -E 's/.*"productVersion": *"([^"]+)".*/\1/')"
ARCH="amd64"
APP="devnulll"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

echo ">> packaging $APP $VERSION ($ARCH)"

# --- shared assets ---------------------------------------------------------
mk_desktop() {
  cat > "$1" <<EOF
[Desktop Entry]
Type=Application
Name=dev>nulll
Comment=Desktop builder for Telegram bots
Exec=devnulll
Icon=devnulll
Categories=Development;Utility;
Terminal=false
StartupWMClass=devnulll
EOF
}

# --- .deb ------------------------------------------------------------------
DEB="$STAGE/deb"
install -d "$DEB/DEBIAN" \
          "$DEB/usr/bin" \
          "$DEB/usr/share/applications" \
          "$DEB/usr/share/icons/hicolor/512x512/apps"

install -m 0755 "$BIN" "$DEB/usr/bin/$APP"
mk_desktop "$DEB/usr/share/applications/$APP.desktop"
install -m 0644 build/appicon.png "$DEB/usr/share/icons/hicolor/512x512/apps/$APP.png"

cat > "$DEB/DEBIAN/control" <<EOF
Package: devnulll
Version: $VERSION
Section: utils
Priority: optional
Architecture: $ARCH
Depends: libwebkit2gtk-4.1-0, libgtk-3-0
Maintainer: dev>nulll <hello@devnulll.dev>
Homepage: https://devnulll.dev
Description: Desktop builder for Telegram bots
 dev>nulll builds polished Telegram bots on a visual canvas —
 design, test offline, and run them locally. Open source (AGPL-3.0).
EOF

dpkg-deb --build --root-owner-group "$DEB" "build/bin/${APP}_${VERSION}_${ARCH}.deb" >/dev/null
echo ">> built build/bin/${APP}_${VERSION}_${ARCH}.deb"

# --- .tar.gz (portable) ----------------------------------------------------
TAR="$STAGE/${APP}-${VERSION}-linux-${ARCH}"
install -d "$TAR"
install -m 0755 "$BIN" "$TAR/$APP"
mk_desktop "$TAR/$APP.desktop"
install -m 0644 build/appicon.png "$TAR/$APP.png"
cat > "$TAR/README.txt" <<EOF
dev>nulll $VERSION — Desktop builder for Telegram bots
https://devnulll.dev

Run:
  ./devnulll

Requires the WebKitGTK 4.1 runtime. On Debian 12+/Ubuntu 22.04+:
  sudo apt install libwebkit2gtk-4.1-0 libgtk-3-0

For a system install (menu entry + icon) prefer the .deb package.
EOF

tar -C "$STAGE" -czf "build/bin/${APP}-${VERSION}-linux-${ARCH}.tar.gz" "$(basename "$TAR")"
echo ">> built build/bin/${APP}-${VERSION}-linux-${ARCH}.tar.gz"

echo ">> done."
ls -la build/bin/
