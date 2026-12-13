#!/bin/sh
# Після видалення пакета. Сам лаунчер (Flatpak користувача) і його дані лишаються в домашній теці —
# пакетний менеджер не може і не повинен чіпати їх. Повністю прибрати: flatpak uninstall --user --delete-data com.shaurma.Launcher
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q /usr/share/applications || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
exit 0
