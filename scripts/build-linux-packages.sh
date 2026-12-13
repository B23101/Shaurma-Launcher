#!/usr/bin/env bash
# build-linux-packages.sh — пакети .deb, .rpm і Arch (.pkg.tar.zst) для Linux.
#
# Усередині пакетів — той самий ShaurmaLauncher.flatpak, що й у релізі, команда shaurma-launcher,
# ярлик і іконка (flatpak/packages/). Залежність одна — flatpak; на першому запуску лаунчер
# ставиться для користувача й далі оновлюється сам, як звичайна Flatpak-версія.
#
#   scripts/build-linux-packages.sh <версія> <ShaurmaLauncher.flatpak> <тека результату>
#
# Потрібен nfpm (https://nfpm.goreleaser.com, MIT): go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.1
set -euo pipefail

VERSION="${1:?версія X.Y.Z}"
BUNDLE="$(cd "$(dirname "${2:?шлях до ShaurmaLauncher.flatpak}")" && pwd)/$(basename "$2")"
OUT="${3:?тека результату}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

[[ "$VERSION" =~ ^[0-9]{1,6}(\.[0-9]{1,6}){2,3}$ ]] || { echo "некоректна версія: $VERSION" >&2; exit 1; }
[[ -f "$BUNDLE" ]] || { echo "немає $BUNDLE" >&2; exit 1; }
command -v nfpm >/dev/null || { echo 'потрібен nfpm: go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.1' >&2; exit 1; }

# Рантайм, який postinstall ставить заздалегідь, — рівно той, що в маніфесті Flatpak.
runtime="$(sed -n 's/^runtime: *//p' "$ROOT/flatpak/com.shaurma.Launcher.yml" | tr -d "'\" \r")"
runtime_ver="$(sed -n 's/^runtime-version: *//p' "$ROOT/flatpak/com.shaurma.Launcher.yml" | tr -d "'\" \r")"
[[ "$runtime" =~ ^[A-Za-z0-9.]+$ && "$runtime_ver" =~ ^[A-Za-z0-9.]+$ ]] || { echo 'не знайшов runtime у com.shaurma.Launcher.yml' >&2; exit 1; }

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"

# CRLF з Windows-чекауту зламав би shebang, тож нормалізуємо всі текстові файли.
for f in shaurma-launcher postinstall.sh postremove.sh; do
  tr -d '\r' < "$ROOT/flatpak/packages/$f" > "$STAGE/$f"
done
printf '%s\n' "$VERSION" > "$STAGE/version"
printf '%s//%s\n' "$runtime" "$runtime_ver" > "$STAGE/runtime"
# Той самий desktop-id, що й у Flatpak: після встановлення в меню лишається один ярлик.
tr -d '\r' < "$ROOT/flatpak/com.shaurma.Launcher.desktop" | grep -v '^#' \
  | sed 's/^Exec=.*/Exec=shaurma-launcher %U/; /^StartupWMClass=/d' > "$STAGE/com.shaurma.Launcher.desktop"
grep -q '^Exec=shaurma-launcher' "$STAGE/com.shaurma.Launcher.desktop"

cat > "$STAGE/nfpm.yaml" <<EOF
name: shaurma-launcher
arch: amd64
platform: linux
version: "$VERSION"
release: "1"
section: games
priority: optional
maintainer: "Shaurma Launcher <https://github.com/B23101/Shaurma-Launcher/issues>"
vendor: Shaurma
homepage: https://shaurma-launcher.org
license: MIT
description: |-
  Minecraft launcher for Shaurma modpacks.
  Installs the Shaurma Launcher Flatpak for the current user on first start;
  the launcher then updates itself.
depends:
  - flatpak
contents:
  - src: "$BUNDLE"
    dst: /usr/lib/shaurma-launcher/ShaurmaLauncher.flatpak
    file_info: {mode: 0644}
  - src: "$STAGE/version"
    dst: /usr/lib/shaurma-launcher/version
    file_info: {mode: 0644}
  - src: "$STAGE/runtime"
    dst: /usr/lib/shaurma-launcher/runtime
    file_info: {mode: 0644}
  - src: "$STAGE/shaurma-launcher"
    dst: /usr/bin/shaurma-launcher
    file_info: {mode: 0755}
  - src: "$STAGE/com.shaurma.Launcher.desktop"
    dst: /usr/share/applications/com.shaurma.Launcher.desktop
    file_info: {mode: 0644}
  - src: "$ROOT/flatpak/shaurma-icon.png"
    dst: /usr/share/icons/hicolor/256x256/apps/com.shaurma.Launcher.png
    file_info: {mode: 0644}
scripts:
  postinstall: "$STAGE/postinstall.sh"
  postremove: "$STAGE/postremove.sh"
rpm:
  group: Amusements/Games
archlinux:
  packager: "Shaurma Launcher <https://github.com/B23101/Shaurma-Launcher/issues>"
EOF

cd "$STAGE"
nfpm package --config nfpm.yaml --packager deb       --target "$OUT/ShaurmaLauncher.deb"
nfpm package --config nfpm.yaml --packager rpm       --target "$OUT/ShaurmaLauncher.rpm"
nfpm package --config nfpm.yaml --packager archlinux --target "$OUT/ShaurmaLauncher.pkg.tar.zst"
ls -la "$OUT"
