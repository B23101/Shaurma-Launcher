# Shaurma Launcher — Flatpak

Linux-версія лаунчера — один пакет Flatpak `ShaurmaLauncher.flatpak`, який лежить у кожному релізі на GitHub.

## Встановлення

```bash
curl -fsSL https://github.com/B23101/Shaurma-Launcher/releases/latest/download/install-linux.sh | bash
```

`install.sh` (у релізі — `install-linux.sh`):

1. якщо flatpak немає — ставить його пакетним менеджером дистрибутива (apt, dnf, zypper, pacman, apk, xbps, eopkg, emerge);
2. качає `ShaurmaLauncher.flatpak` з останнього релізу й звіряє SHA-256 із `SHA256SUMS`;
3. ставить лаунчер для поточного користувача (навіть якщо вже є системна копія: її без прав адміністратора не оновити, а користувацька оновлюється сама; стару системну скрипт підказує прибрати `sudo flatpak uninstall --system com.shaurma.Launcher`). Рантайм `org.gnome.Platform//50` (GTK4, WebKitGTK 6.0) і драйвери GL flatpak бере з flathub сам.

Вручну: завантажте `ShaurmaLauncher.flatpak` і виконайте `flatpak install --user ShaurmaLauncher.flatpak` (або відкрийте файл у «Програмах»/Discover).

### Пакети .deb, .rpm, Arch

`ShaurmaLauncher.deb`, `ShaurmaLauncher.rpm` і `ShaurmaLauncher.pkg.tar.zst` у релізі — для тих, хто ставить програми пакетним
менеджером (`sudo apt install ./ShaurmaLauncher.deb`, `sudo dnf install ./ShaurmaLauncher.rpm`, `sudo pacman -U ShaurmaLauncher.pkg.tar.zst`).
Усередині той самий `ShaurmaLauncher.flatpak`, команда `shaurma-launcher` і ярлик з тим самим desktop-id (`packages/`):

- залежність одна — `flatpak`, пакетний менеджер ставить її сам;
- `postinstall` заздалегідь ставить рантайм GNOME у системну інсталяцію flatpak (без мережі — не помилка);
- перший запуск `shaurma-launcher` ставить лаунчер для користувача; далі він оновлюється сам, без root. Якщо пакет новіший
  за встановлену копію (оновили пакет, а автооновлення вимкнене), `shaurma-launcher` перевстановлює її з пакета.

Збирає `scripts/build-linux-packages.sh <версія> <ShaurmaLauncher.flatpak> <тека>` (потрібен [nfpm](https://nfpm.goreleaser.com), MIT).

## Збірка

```bash
scripts/build-linux-flatpak.sh <версія> <тека з frontend.zip і updater-frontend.zip> <тека результату>
```

Скрипт однаковий для GitHub (job `linux-flatpak` у `.github/workflows/build-launcher.yml`) і для WSL/Linux. Потрібні `flatpak`, `flatpak-builder`, `unzip`. У WSL задайте `FLATPAK_WORK_DIR=$HOME/...`, щоб проміжні файли лежали на диску Linux, а не в `/mnt/c`.

- `com.shaurma.Launcher.yml` — маніфест. Код компілюється всередині `org.gnome.Sdk//50`, тож бінарники гарантовано сумісні з рантаймом на будь-якому дистрибутиві.
- `build-in-sdk.sh` — збирає `ShaurmLauncher`, `backend.so`, `updater.so` і ставить їх у `/app` разом із запеченим набором `/app/shaurma-seed` (фронтенд і `launcher-version.json`).
- У пакеті також `wl-clipboard` (буфер обміну на Wayland) і `xrandr` (потрібен старим версіям Minecraft на LWJGL 2).

## Оновлення

Shell і бібліотеки лежать у read-only `/app`, тому нова версія = новий пакет. Pack Manager вносить SHA-256 `ShaurmaLauncher.flatpak`
у підписаний маніфест релізу (платформа `linux-amd64`). Updater у Flatpak (`updater-backend/internal/core/flatpak_update.go`):

1. качає пакет, перевіряє підпис маніфесту і SHA-256;
2. визначає, у якій інсталяції (user/system) стоїть запущена копія, — питає сам flatpak, а не вгадує за шляхом;
3. `flatpak-spawn --host flatpak install --reinstall --bundle …` (дозвіл `--talk-name=org.freedesktop.Flatpak`), з повтором при збої;
   Якщо лаунчер стоїть у системній інсталяції, а flatpak відмовляє без прав адміністратора («system operation InstallBundle not allowed for user»: з `--noninteractive` polkit пароль не питає), нова версія ставиться в користувацьку інсталяцію; `flatpak run` без `--system` бере її першою, рантайм — із системної. Перевірка й перезапуск далі йдуть з `--user`;
4. **перевіряє результат**: читає версію з нового розгортання через `flatpak run --command=cat … /app/shaurma-seed/launcher-version.json`
   (заодно перевіряє, що рантайм є і пісочниця стартує). Не та версія — оновлення не зараховується;
5. пише маркер `flatpak-update.json` і перезапускає лаунчер, коли поточний процес завершиться (`flatpak ps`).
   Нова копія на старті звіряє маркер із версією, яка реально працює. Дві невдачі поспіль для однієї версії — пауза 6 год, без циклу перевстановлень.

Окремі файли (backend, frontend) у Flatpak не оновлюються взагалі: інакше маніфест у теці даних показував би версію, якої немає в `/app`.
Shell розкладає запечений набір щоразу, коли змінюється commit пакета (`.flatpak-seed-commit`), тож набір у `~/.var/app/com.shaurma.Launcher`
завжди з тієї самої збірки, що й shell. Журнал — `update.log` у теці даних.

Перевірка вручну в справжній пісочниці (WSL/Linux) — `updater-backend/internal/core/flatpak_e2e_test.go`.

## Дозволи пісочниці

Мережа, GPU (`--device=dri`), Wayland і X11 (гра працює через X11/XWayland), звук (`--socket=pulseaudio`), трей і сповіщення,
автозапуск (`~/.config/autostart`), Discord Rich Presence, доступ до flatpak на хості для самооновлення.
