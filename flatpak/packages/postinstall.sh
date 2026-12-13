#!/bin/sh
# Після встановлення пакета (.deb/.rpm/Arch). Виконується від root.
# Рантайм GNOME ставимо заздалегідь у системну інсталяцію flatpak — тут видно прогрес пакетного
# менеджера, а перший запуск лаунчера (встановлення для користувача) займає секунди: користувацька
# копія бере рантайм із системної. Без мережі — не помилка: рантайм докачає перший запуск.
FLATHUB=https://dl.flathub.org/repo/flathub.flatpakrepo
RUNTIME="$(cat /usr/lib/shaurma-launcher/runtime 2>/dev/null || true)"

if command -v flatpak >/dev/null 2>&1 && [ -n "$RUNTIME" ]; then
  flatpak remote-add --system --if-not-exists flathub "$FLATHUB" >/dev/null 2>&1 || true
  if ! flatpak info --system "$RUNTIME" >/dev/null 2>&1; then
    echo "Shaurma Launcher: installing $RUNTIME from Flathub (one time)…"
    if command -v timeout >/dev/null 2>&1; then
      timeout 1200 flatpak install --system --noninteractive -y flathub "$RUNTIME" || true
    else
      flatpak install --system --noninteractive -y flathub "$RUNTIME" || true
    fi
  fi
fi

command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q /usr/share/applications || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
exit 0
