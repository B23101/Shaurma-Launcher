package core

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"shrm-updater-backend/internal/manifest"
)

func TestFilterFlatpakBundle(t *testing.T) {
	list := []manifest.Component{{Path: "backend.so"}, {Path: "ShaurmaLauncher.flatpak"}, {Path: "frontend.zip", Kind: "archive"}}
	if got := filterFlatpakBundle(list, true); len(got) != 1 || got[0].Path != "ShaurmaLauncher.flatpak" {
		t.Fatalf("у Flatpak має лишитися тільки пакет: %+v", got)
	}
	if got := filterFlatpakBundle(list, false); len(got) != 2 || isFlatpakBundle(got[0]) || isFlatpakBundle(got[1]) {
		t.Fatalf("поза Flatpak пакет не качається: %+v", got)
	}
}

const testCommit = "10fc8296d49ba85f2f1f096d53162327a19eb05d7033984d5dace520ade173db"

func TestParseFlatpakInfo(t *testing.T) {
	user := "[Application]\nname=com.shaurma.Launcher\nruntime=runtime/org.gnome.Platform/x86_64/50\n\n[Instance]\napp-path=/home/u/.local/share/flatpak/app/com.shaurma.Launcher/x86_64/master/abc/files\napp-commit=" + testCommit + "\n"
	info, err := parseFlatpakInfo(user)
	if err != nil || info.AppID != "com.shaurma.Launcher" || info.System || info.Commit != testCommit {
		t.Fatalf("user: %+v %v", info, err)
	}
	want := []string{"flatpak", "install", "--user", "--noninteractive", "-y", "--reinstall", "--bundle", "/x/a.flatpak"}
	if got := flatpakInstallArgs(info, "/x/a.flatpak", false); !reflect.DeepEqual(got, want) {
		t.Fatalf("args: %v", got)
	}
	if got := strings.Join(flatpakInstallArgs(info, "/x/a.flatpak", true), " "); !strings.Contains(got, "--no-deps --no-related --bundle") {
		t.Fatalf("швидке оновлення не має чіпати рантайм: %s", got)
	}
	sys := "[Application]\nname=com.shaurma.Launcher\n[Instance]\napp-path=/var/lib/flatpak/app/com.shaurma.Launcher/x86_64/master/abc/files\napp-commit=../../etc\n"
	if info, _ := parseFlatpakInfo(sys); !info.System || info.Commit != "" || flatpakInstallArgs(info, "b", false)[2] != "--system" {
		t.Fatalf("system: %+v", info)
	}
	if _, err := parseFlatpakInfo("[Application]\nname=x; rm -rf /\n"); err == nil {
		t.Fatal("некоректний app-id має відхилятися")
	}
}

// fakeHost імітує flatpak на хості: після install show-commit і seed-маніфест віддають нову збірку.
type fakeHost struct {
	location      string
	installed     string // версія після install
	newCommit     string
	installErrs   int
	installCalls  int
	calls         []string
	installedOnce bool
}

func (h *fakeHost) run(_ context.Context, args ...string) ([]byte, error) {
	line := strings.Join(args, " ")
	h.calls = append(h.calls, line)
	switch {
	case line == "flatpak --version", strings.HasPrefix(line, "test -r"), strings.HasPrefix(line, "flatpak remote-add"):
		return []byte("Flatpak 1.14.6\n"), nil
	case strings.HasPrefix(line, "flatpak info --user --show-location"):
		return []byte(h.location + "\n"), nil
	case strings.HasPrefix(line, "flatpak info --system --show-location"):
		return nil, errors.New("not installed")
	case strings.HasPrefix(line, "flatpak install"):
		h.installCalls++
		if h.installCalls <= h.installErrs {
			return nil, errors.New("network")
		}
		h.installedOnce = true
		return nil, nil
	case strings.HasPrefix(line, "flatpak info --user --show-commit"):
		if h.installedOnce {
			return []byte(h.newCommit + "\n"), nil
		}
		return []byte(testCommit + "\n"), nil
	case strings.HasPrefix(line, "flatpak run --user --command=cat"):
		return []byte(`{"version":"` + h.installed + `"}`), nil
	}
	return nil, errors.New("unexpected: " + line)
}

func withHost(t *testing.T, h *fakeHost) {
	t.Helper()
	prev, prevDelay := hostCommand, flatpakRetryDelay
	hostCommand, flatpakRetryDelay = h.run, time.Millisecond
	t.Cleanup(func() { hostCommand, flatpakRetryDelay = prev, prevDelay })
	installThroughHostCommand(t)
}

// installThroughHostCommand спрямовує встановлення в підмінений hostCommand.
func installThroughHostCommand(t *testing.T) {
	t.Helper()
	prev := hostInstall
	hostInstall = func(ctx context.Context, _ string, args []string) error {
		_, err := hostCommand(ctx, args...)
		return err
	}
	t.Cleanup(func() { hostInstall = prev })
}

func testInfo() flatpakInfo {
	return flatpakInfo{
		AppID:   "com.shaurma.Launcher",
		Commit:  testCommit,
		AppPath: "/home/u/.local/share/flatpak/app/com.shaurma.Launcher/x86_64/stable/" + testCommit + "/files",
		System:  true, // евристика помилилася — scope має уточнитися через flatpak info
	}
}

func TestInstallFlatpakBundleVerifiesVersion(t *testing.T) {
	h := &fakeHost{location: "/home/u/.local/share/flatpak/app/com.shaurma.Launcher/x86_64/stable/" + testCommit, installed: "2.9.0", newCommit: strings.Repeat("b", 64), installErrs: 1}
	withHost(t, h)
	info, got, err := installFlatpakBundleAs(context.Background(), t.TempDir(), testInfo(), "/d/ShaurmaLauncher.flatpak", "2.9.0", "2.8.10")
	if err != nil || got != "2.9.0" || info.System {
		t.Fatalf("очікувалось успішне встановлення в --user: info=%+v got=%q err=%v\n%v", info, got, err, h.calls)
	}
	if h.installCalls != 2 {
		t.Fatalf("тимчасовий збій install має повторюватися: %d", h.installCalls)
	}
}

func TestInstallFlatpakBundleDetectsStaleInstall(t *testing.T) {
	// flatpak відзвітував успіх, але розгорнута стара збірка: нова версія не записується.
	h := &fakeHost{location: "/home/u/.local/share/flatpak/app/com.shaurma.Launcher/x86_64/stable/" + testCommit, installed: "2.8.10", newCommit: testCommit}
	withHost(t, h)
	if _, _, err := installFlatpakBundleAs(context.Background(), t.TempDir(), testInfo(), "/d/b.flatpak", "2.9.0", "2.8.10"); err == nil || !strings.Contains(err.Error(), "2.8.10") {
		t.Fatalf("очікувалась помилка про стару версію, отримано %v", err)
	}
}

func TestFlatpakPendingLifecycle(t *testing.T) {
	dir := t.TempDir()
	cb := Callbacks{Lang: "en"}
	if err := saveFlatpakPending(dir, flatpakPending{Target: "2.9.0", From: "2.8.10", Attempts: 1, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// Після перезапуску працює стара версія → маркер стає «невдалим», а не зникає.
	if msg := checkFlatpakPending(dir, "2.8.10", cb); msg != "" {
		t.Fatalf("невдача не має показуватися як успіх: %q", msg)
	}
	p, ok := loadFlatpakPending(dir)
	if !ok || !p.Failed {
		t.Fatalf("маркер має позначити невдачу: %+v", p)
	}
	if flatpakRetryBlocked(dir, "2.9.0", time.Now()) {
		t.Fatal("одна невдача ще не блокує повтор")
	}
	p.Attempts = 2
	_ = saveFlatpakPending(dir, p)
	if !flatpakRetryBlocked(dir, "2.9.0", time.Now()) || flatpakRetryBlocked(dir, "2.9.1", time.Now()) || flatpakRetryBlocked(dir, "2.9.0", time.Now().Add(flatpakRetryPause+time.Minute)) {
		t.Fatal("блок повтору лише для тієї самої версії й лише на паузу")
	}
	// Нова версія справді запрацювала → маркер прибирається.
	if msg := checkFlatpakPending(dir, "2.9.0", cb); msg != "Updated to 2.9.0" {
		t.Fatalf("msg=%q", msg)
	}
	if _, ok := loadFlatpakPending(dir); ok {
		t.Fatal("маркер мав зникнути")
	}
}

const systemLoc = "/var/lib/flatpak/app/com.shaurma.Launcher/x86_64/stable/" + testCommit

func TestIsFlatpakPermissionDenied(t *testing.T) {
	for msg, want := range map[string]bool{
		"flatpak: exit status 1: Помилка: Flatpak system operation InstallBundle not allowed for user": true,
		"flatpak: exit status 1: Authorization required":                                               true,
		"flatpak: exit status 1: network is unreachable":                                               false,
	} {
		if got := isFlatpakPermissionDenied(errors.New(msg)); got != want {
			t.Errorf("%q: %v, очікували %v", msg, got, want)
		}
	}
	if isFlatpakPermissionDenied(nil) {
		t.Error("nil не є відмовою")
	}
}

// Лаунчер стоїть у системній інсталяції, а `flatpak install --system` без прав відмовляє (polkit):
// ставимо в користувацьку, а перевірка версії й перезапуск мають іти вже з --user.
func TestInstallFlatpakBundleFallsBackToUserWhenSystemDenied(t *testing.T) {
	var calls []string
	userInstalled := false
	prev, prevDelay := hostCommand, flatpakRetryDelay
	flatpakRetryDelay = time.Millisecond
	t.Cleanup(func() { hostCommand, flatpakRetryDelay = prev, prevDelay })
	installThroughHostCommand(t)
	hostCommand = func(_ context.Context, args ...string) ([]byte, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		switch {
		case line == "flatpak --version", strings.HasPrefix(line, "test -r"), strings.HasPrefix(line, "flatpak remote-add --user"):
			return []byte("ok\n"), nil
		case strings.HasPrefix(line, "flatpak info --user --show-location"):
			return nil, errors.New("not installed in user")
		case strings.HasPrefix(line, "flatpak info --system --show-location"):
			return []byte(systemLoc + "\n"), nil
		case strings.HasPrefix(line, "flatpak install --system"):
			return nil, errors.New("flatpak: exit status 1: Помилка: Flatpak system operation InstallBundle not allowed for user")
		case strings.HasPrefix(line, "flatpak install --user"):
			userInstalled = true
			return nil, nil
		case strings.HasPrefix(line, "flatpak info --user --show-commit"):
			if userInstalled {
				return []byte(strings.Repeat("c", 64) + "\n"), nil
			}
			return nil, errors.New("not installed in user")
		case strings.HasPrefix(line, "flatpak run --user --command=cat"):
			return []byte(`{"version":"2.9.0"}`), nil
		}
		return nil, errors.New("unexpected: " + line)
	}
	info := flatpakInfo{AppID: "com.shaurma.Launcher", Commit: testCommit, AppPath: systemLoc + "/files", System: true}
	got, ver, err := installFlatpakBundleAs(context.Background(), t.TempDir(), info, "/d/ShaurmaLauncher.flatpak", "2.9.0", "2.8.10")
	if err != nil || ver != "2.9.0" {
		t.Fatalf("очікувалось успішне встановлення в --user: ver=%q err=%v\n%s", ver, err, strings.Join(calls, "\n"))
	}
	if got.System || got.scope() != "--user" {
		t.Fatalf("після відкату перезапуск має йти з --user: %+v", got)
	}
	systemTries := 0
	for _, c := range calls {
		if strings.HasPrefix(c, "flatpak install --system") {
			systemTries++
		}
		if strings.HasPrefix(c, "flatpak run --system") || strings.HasPrefix(c, "flatpak info --system --show-commit") {
			t.Errorf("перевірка має йти з --user: %q", c)
		}
	}
	if systemTries != 1 {
		t.Errorf("відмову в правах не повторюємо: спроб --system %d", systemTries)
	}
}
