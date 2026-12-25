package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"shrm-updater-backend/internal/download"
	"shrm-updater-backend/internal/manifest"
)

// Оновлення Linux-версії. Лаунчер у Flatpak живе в read-only /app, тож нова версія — це новий пакет
// ShaurmaLauncher.flatpak, який ставить flatpak на хості (flatpak-spawn --host). Версію вважаємо
// встановленою лише тоді, коли нова збірка реально розгорнута й запускається: після install читаємо
// версію з нового розгортання через `flatpak run --command=cat`, а після перезапуску ще раз звіряємо
// маркер flatpak-update.json із версією, яка справді працює.

// isFlatpakBundle — компонент є пакетом Flatpak (увесь лаунчер для Linux).
func isFlatpakBundle(c manifest.Component) bool {
	return strings.HasSuffix(strings.ToLower(c.Path), ".flatpak")
}

// filterFlatpakBundle — у Flatpak качаємо лише пакет (решта всередині нього), поза Flatpak — усе, крім пакета.
func filterFlatpakBundle(list []manifest.Component, inFlatpak bool) []manifest.Component {
	out := make([]manifest.Component, 0, len(list))
	for _, c := range list {
		if isFlatpakBundle(c) == inFlatpak {
			out = append(out, c)
		}
	}
	return out
}

var (
	flatpakAppIDRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_-]+){2,}$`)
	flatpakCommitRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// flathubRepoURL — звідки flatpak бере рантайм org.gnome.Platform, якщо нова версія потребує іншого.
const flathubRepoURL = "https://dl.flathub.org/repo/flathub.flatpakrepo"

// seedManifestPath — маніфест, запечений у пакет (scripts/build-linux-flatpak.sh → build-in-sdk.sh).
const seedManifestPath = "/app/shaurma-seed/launcher-version.json"

// flatpakInfo — що з /.flatpak-info потрібно оновлювачу.
type flatpakInfo struct {
	AppID   string
	Commit  string
	AppPath string
	System  bool
}

func (i flatpakInfo) scope() string {
	if i.System {
		return "--system"
	}
	return "--user"
}

// parseFlatpakInfo читає name= ([Application]) та app-path=/app-commit= ([Instance]).
func parseFlatpakInfo(text string) (flatpakInfo, error) {
	var info flatpakInfo
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch {
		case section == "[Application]" && k == "name":
			info.AppID = v
		case section == "[Instance]" && k == "app-path":
			info.AppPath = v
			// Попереднє припущення; resolveFlatpakScope уточнює його через сам flatpak.
			info.System = !strings.Contains(v, "/.local/share/flatpak/")
		case section == "[Instance]" && k == "app-commit":
			if flatpakCommitRe.MatchString(v) {
				info.Commit = v
			}
		}
	}
	if !flatpakAppIDRe.MatchString(info.AppID) {
		return info, fmt.Errorf("невідомий app-id Flatpak %q", info.AppID)
	}
	return info, nil
}

func readFlatpakInfo() (flatpakInfo, error) {
	raw, err := os.ReadFile(flatpakInfoPath)
	if err != nil {
		return flatpakInfo{}, err
	}
	return parseFlatpakInfo(string(raw))
}

// flatpakInstallArgs — команда перевстановлення пакета. appOnly не чіпає рантайм: оновлюється лише лаунчер,
// тож це триває секунди, а бібліотеки, з якими працює відкрите вікно, лишаються на місці.
func flatpakInstallArgs(info flatpakInfo, bundle string, appOnly bool) []string {
	args := []string{"flatpak", "install", info.scope(), "--noninteractive", "-y", "--reinstall"}
	if appOnly {
		args = append(args, "--no-deps", "--no-related")
	}
	return append(args, "--bundle", bundle)
}

// hostCommand запускає команду на хості (поза пісочницею). Змінна — щоб тести могли підмінити хост.
var hostCommand = func(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "flatpak-spawn", append([]string{"--host"}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(string(out))
		}
		return out, fmt.Errorf("%s: %v: %s", args[0], err, tail(msg, 400))
	}
	return out, nil
}

func tail(s string, n int) string {
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}

// resolveFlatpakScope визначає, у якій інсталяції (user/system) живе запущена копія: питаємо
// сам flatpak, де розгорнутий застосунок, і порівнюємо з app-path з /.flatpak-info. Евристика
// з parseFlatpakInfo лишається запасною (нестандартні FLATPAK_USER_DIR, старі версії flatpak).
func resolveFlatpakScope(ctx context.Context, info flatpakInfo) flatpakInfo {
	if info.AppPath == "" {
		return info
	}
	for _, system := range []bool{false, true} {
		probe := info
		probe.System = system
		out, err := hostCommand(ctx, "flatpak", "info", probe.scope(), "--show-location", info.AppID)
		if err != nil {
			continue
		}
		loc := strings.TrimRight(strings.TrimSpace(string(out)), "/")
		if loc != "" && (info.AppPath == loc || strings.HasPrefix(info.AppPath, loc+"/")) {
			return probe
		}
	}
	return info
}

// installedFlatpakVersion — версія, яку реально запустить `flatpak run` (нове розгортання), і його commit.
func installedFlatpakVersion(ctx context.Context, info flatpakInfo) (version, commit string, err error) {
	out, err := hostCommand(ctx, "flatpak", "info", info.scope(), "--show-commit", info.AppID)
	if err != nil {
		return "", "", err
	}
	commit = strings.TrimSpace(string(out))
	// Запуск через flatpak run заодно перевіряє, що рантайм нової версії є і пісочниця стартує.
	out, err = hostCommand(ctx, "flatpak", "run", info.scope(), "--command=cat", info.AppID, seedManifestPath)
	if err != nil {
		return "", commit, err
	}
	version, err = parseManifestVersion(out)
	return version, commit, err
}

func parseManifestVersion(raw []byte) (string, error) {
	var m struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", fmt.Errorf("маніфест нової версії: %w", err)
	}
	v := strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	if v == "" {
		return "", errors.New("у маніфесті нової версії немає version")
	}
	return v, nil
}

// runningFlatpakVersion — версія, запечена в поточний (запущений) пакет.
func runningFlatpakVersion() string {
	raw, err := os.ReadFile(seedManifestPath)
	if err != nil {
		return ""
	}
	v, _ := parseManifestVersion(raw)
	return v
}

// installFlatpakBundle ставить пакет на хості й перевіряє, що встановилася саме want (або новіша).
func installFlatpakBundle(ctx context.Context, dir, bundle, want string) (flatpakInfo, string, error) {
	info, err := readFlatpakInfo()
	if err != nil {
		return info, "", err
	}
	if _, err := exec.LookPath("flatpak-spawn"); err != nil {
		return info, "", errors.New("flatpak-spawn недоступний")
	}
	return installFlatpakBundleAs(ctx, dir, info, bundle, want, runningFlatpakVersion())
}

// installFlatpakBundleAs — сам процес встановлення й перевірки (окремо від /.flatpak-info для тестів).
func installFlatpakBundleAs(ctx context.Context, dir string, info flatpakInfo, bundle, want, running string) (flatpakInfo, string, error) {
	if _, err := hostCommand(ctx, "flatpak", "--version"); err != nil {
		return info, "", fmt.Errorf("flatpak на системі недоступний: %w", err)
	}
	// Пакет лежить у ~/.var/app/<id>, який flatpak монтує за тим самим шляхом; переконуємось, що хост його бачить.
	if _, err := hostCommand(ctx, "test", "-r", bundle); err != nil {
		return info, "", fmt.Errorf("система не бачить завантажений пакет %s", bundle)
	}
	info = resolveFlatpakScope(ctx, info)
	got, err := deployFlatpak(ctx, dir, info, bundle, want, running)
	if err != nil && info.System && isFlatpakPermissionDenied(err) {
		// Системну інсталяцію без прав адміністратора не оновити: з --noninteractive polkit пароль не питає
		// і відмовляє. Ставимо в користувацьку (як install.sh і пакети): `flatpak run` без --system бере її
		// першою, а рантайм GNOME береться з системної. Далі перевірка й перезапуск ідуть уже з --user.
		info.System = false
		got, err = deployFlatpak(ctx, dir, info, bundle, want, running)
	}
	return info, got, err
}

// deployFlatpak ставить пакет і перевіряє, що запускається саме він. Спершу оновлюється лише лаунчер;
// якщо новій версії бракує рантайму, виконується повне встановлення.
func deployFlatpak(ctx context.Context, dir string, info flatpakInfo, bundle, want, running string) (string, error) {
	check := func() (string, error) {
		vctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		got, commit, err := installedFlatpakVersion(vctx, info)
		if err != nil {
			return "", fmt.Errorf("не вдалося перевірити встановлену версію: %w", err)
		}
		return got, freshFlatpak(info, got, commit, want, running)
	}
	err := hostInstall(ctx, dir, flatpakInstallArgs(info, bundle, true))
	if err == nil {
		if got, err := check(); err == nil {
			return got, nil
		}
	} else if isFlatpakPermissionDenied(err) {
		return "", err
	}
	if !info.System {
		// Нова версія може потребувати нового рантайму GNOME; без remote flathub install впаде.
		_, _ = hostCommand(ctx, "flatpak", "remote-add", "--user", "--if-not-exists", "flathub", flathubRepoURL)
	}
	if err := installWithRetry(ctx, dir, info, bundle); err != nil {
		return "", fmt.Errorf("flatpak install: %w", err)
	}
	return check()
}

// freshFlatpak перевіряє, що розгорнуто саме потрібну версію, а не ту, що працює зараз.
func freshFlatpak(info flatpakInfo, got, commit, want, running string) error {
	if !compareTarget(got, want) {
		return fmt.Errorf("після встановлення працює %s, а не %s", got, want)
	}
	if info.Commit != "" && commit == info.Commit && manifest.CompareVersions(got, running) <= 0 {
		return errors.New("flatpak лишив попередню збірку")
	}
	return nil
}

// compareTarget — чи версія got не старіша за потрібну.
func compareTarget(got, want string) bool { return manifest.CompareVersions(got, want) >= 0 }

var flatpakRetryDelay = 3 * time.Second

// installWithRetry — flatpak install з однією повторною спробою при тимчасовому збої (мережа, рантайм).
// Відмова в правах повторюватись не буде: другий раз нічого не змінить.
func installWithRetry(ctx context.Context, dir string, info flatpakInfo, bundle string) error {
	args := flatpakInstallArgs(info, bundle, false)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return lastErr
			case <-time.After(flatpakRetryDelay):
			}
		}
		if lastErr = hostInstall(ctx, dir, args); lastErr == nil {
			return nil
		}
		if isFlatpakPermissionDenied(lastErr) {
			return lastErr
		}
	}
	return lastErr
}

// isFlatpakPermissionDenied — flatpak/polkit відмовили в системній операції (напр. «Flatpak system operation
// InstallBundle not allowed for user»). Повідомлення від системного помічника flatpak, англійською.
func isFlatpakPermissionDenied(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	for _, s := range []string{"not allowed for user", "not authorized", "polkit", "authorization"} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

// relaunchFlatpak запускає нову версію, коли поточний процес завершиться (інакше «один екземпляр»
// Wails закриє нову копію одразу). flatpak ps є з 1.2; без нього просто чекаємо дві секунди.
func relaunchFlatpak(info flatpakInfo) error {
	script := `sleep 1; i=0; while [ $i -lt 40 ] && flatpak ps --columns=application 2>/dev/null | grep -qx "$1"; do sleep 0.25; i=$((i+1)); done; exec flatpak run ` + info.scope() + ` "$1"`
	cmd := exec.Command("flatpak-spawn", "--host", "sh", "-c", script, "sh", info.AppID)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// ── маркер незавершеного оновлення ───────────────────────────────────────────

const flatpakPendingFile = "flatpak-update.json"

// flatpakPending — що ми ставили і скільки разів пробували.
type flatpakPending struct {
	Target   string    `json:"target"`
	From     string    `json:"from"`
	Attempts int       `json:"attempts"`
	Failed   bool      `json:"failed,omitempty"`
	Error    string    `json:"error,omitempty"`
	At       time.Time `json:"at"`
}

// flatpakRetryPause — після двох невдалих спроб тієї самої версії не перевстановлюємо її на кожному старті.
const flatpakRetryPause = 6 * time.Hour

func loadFlatpakPending(dir string) (flatpakPending, bool) {
	var p flatpakPending
	raw, err := os.ReadFile(filepath.Join(dir, flatpakPendingFile))
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Target == "" {
		return flatpakPending{}, false
	}
	return p, true
}

func saveFlatpakPending(dir string, p flatpakPending) error {
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, flatpakPendingFile+".tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, flatpakPendingFile))
}

// flatpakRetryBlocked — ця версія вже двічі не встановилася нещодавно.
func flatpakRetryBlocked(dir, target string, now time.Time) bool {
	p, ok := loadFlatpakPending(dir)
	return ok && p.Failed && p.Target == target && p.Attempts >= 2 && now.Sub(p.At) < flatpakRetryPause
}

// checkFlatpakPending — на старті звіряє маркер із версією, яка реально працює. Повертає повідомлення
// для splash (порожнє — нічого показувати).
func checkFlatpakPending(dir, running string, cb Callbacks) string {
	p, ok := loadFlatpakPending(dir)
	if !ok || running == "" {
		return ""
	}
	if manifest.CompareVersions(running, p.Target) >= 0 {
		_ = os.Remove(filepath.Join(dir, flatpakPendingFile))
		updateLog(dir, "flatpak: оновлення %s → %s підтверджено після перезапуску", p.From, running)
		return cb.tr("Оновлено до %s", "Updated to %s", running)
	}
	if !p.Failed {
		p.Failed = true
		p.Error = "після перезапуску працює " + running
		p.At = time.Now()
		_ = saveFlatpakPending(dir, p)
		updateLog(dir, "flatpak: оновлення до %s не застосувалося, працює %s", p.Target, running)
	}
	return ""
}

// applyFlatpakUpdate ставить завантажений пакет, перевіряє результат і перезапускає лаунчер.
// Повертає повідомлення для splash, якщо оновлення не відбулося (тоді запускається поточна версія).
func applyFlatpakUpdate(ctx context.Context, dir string, downloaded []download.DownloadedComponent, version, current string, cb Callbacks, onInstalled func()) string {
	var bundle string
	for _, dc := range downloaded {
		if isFlatpakBundle(dc.Component) {
			bundle = dc.TempPath
			break
		}
	}
	if bundle == "" {
		return cb.tr("В оновленні немає пакета Flatpak", "The update has no Flatpak package")
	}
	p, ok := loadFlatpakPending(dir)
	if !ok || p.Target != version {
		p = flatpakPending{Target: version, From: current}
	}
	p.Attempts++
	p.Failed, p.Error, p.At = false, "", time.Now()
	_ = saveFlatpakPending(dir, p)
	updateLog(dir, "flatpak: встановлення %s (було %s, спроба %d)", version, current, p.Attempts)

	info, got, err := installFlatpakBundle(ctx, dir, bundle, version)
	if err != nil {
		p.Failed, p.Error, p.At = true, tail(err.Error(), 300), time.Now()
		_ = saveFlatpakPending(dir, p)
		updateLog(dir, "flatpak: помилка: %v", err)
		saveNotice(dir, version, tail(err.Error(), 300))
		return cb.tr("Не вдалося встановити оновлення: ", "Couldn't install the update: ") + tail(err.Error(), 200)
	}
	updateLog(dir, "flatpak: встановлено й перевірено %s (%s)", got, info.scope())
	if onInstalled != nil {
		onInstalled()
	}
	return restartUpdatedFlatpak(dir, info, got, cb)
}

// restartUpdatedFlatpak закриває цей процес і запускає розгорнуту версію. Повертається лише в разі помилки.
func restartUpdatedFlatpak(dir string, info flatpakInfo, version string, cb Callbacks) string {
	clearDownloads(dir)
	notify(cb, StatusLaunching, cb.tr("Оновлено до %s — перезапуск…", "Updated to %s — restarting…", version))
	if err := relaunchFlatpak(info); err != nil {
		updateLog(dir, "flatpak: перезапуск: %v", err)
		return cb.tr("Оновлення встановлено, перезапустіть лаунчер", "Update installed, please restart the launcher")
	}
	time.Sleep(launchPause)
	os.Exit(0)
	return ""
}

// updateLog — короткий журнал оновлень у теці даних (update.log, до ~256 КБ).
func updateLog(dir, format string, args ...interface{}) {
	path := filepath.Join(dir, "update.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 256<<10 {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}
