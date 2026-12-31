package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/jvmargs"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/netproxy"
	"shaurma-launcher-backend/internal/sessions"
)

// Твінки — кілька офлайн-гравців тієї самої збірки, які лаунчер запускає одразу на сервер, щоб розробник
// перевірив його функції з кількома гравцями. Кожен має власний профіль гри й не змінює файлів збірки.

const (
	twinMaxCount    = 10
	twinMinRAMMB    = 1024
	twinMaxRAMMB    = 8192
	twinMaxDelaySec = 120
	twinLogLines    = 2000
)

// Стани твінка.
const (
	twinStopped    = "stopped"
	twinWaiting    = "waiting"
	twinStarting   = "starting"
	twinLoading    = "loading"
	twinConnecting = "connecting"
	twinOnline     = "online"
	twinKicked     = "kicked"
	twinStopping   = "stopping"
	twinFailed     = "failed"
)

// TwinSettings — налаштування твінків збірки. У Nick {num} замінюється номером твінка.
type TwinSettings struct {
	Count      int    `json:"count"`
	RAMMB      int    `json:"ramMb"`
	Nick       string `json:"nick"`
	Server     string `json:"server"`
	ShowWindow bool   `json:"showWindow"`
	DelaySec   int    `json:"delaySec"`
}

// TwinView — стан одного твінка для інтерфейсу.
type TwinView struct {
	Num       int    `json:"num"`
	Nick      string `json:"nick"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
	Visible   bool   `json:"visible"`
	StartedAt int64  `json:"startedAt,omitempty"`
}

// TwinsView — налаштування й стан усіх твінків збірки.
type TwinsView struct {
	Settings      TwinSettings `json:"settings"`
	Twins         []TwinView   `json:"twins"`
	WindowControl bool         `json:"windowControl"`
}

// twin — один твінок. Поля захищає twinsMu.
type twin struct {
	num      int
	nick     string
	status   string
	message  string
	visible  bool
	want     bool
	started  time.Time
	pid      int
	launcher *minecraft.Launcher
	done     chan struct{}
	buf      *console.Buffer
}

func (t *twin) alive() bool { return t.launcher != nil }

// twinGroup — твінки однієї збірки. launchMu пропускає лише один запуск за раз.
type twinGroup struct {
	launchMu sync.Mutex
	twins    map[int]*twin
}

var (
	twinsMu    sync.Mutex
	twinGroups = map[string]*twinGroup{}
	twinsQuit  bool
)

func twinGroupLocked(packID string) *twinGroup {
	g := twinGroups[packID]
	if g == nil {
		g = &twinGroup{twins: map[int]*twin{}}
		twinGroups[packID] = g
	}
	return g
}

func (a *App) twinsRoot() string { return filepath.Join(a.cfg.Dir(), "twins") }

func (a *App) twinsPackDir(packID string) string { return filepath.Join(a.twinsRoot(), packID) }

func (a *App) twinSettingsPath(packID string) string {
	return filepath.Join(a.twinsPackDir(packID), "settings.json")
}

func defaultTwinSettings() TwinSettings {
	return TwinSettings{Count: 2, RAMMB: twinMinRAMMB, Nick: "Test{num}", DelaySec: 5}
}

func (a *App) loadTwinSettings(packID string) TwinSettings {
	s := defaultTwinSettings()
	if data, err := os.ReadFile(a.twinSettingsPath(packID)); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return clampTwinSettings(s)
}

func clampTwinSettings(s TwinSettings) TwinSettings {
	s.Count = min(max(s.Count, 1), twinMaxCount)
	s.RAMMB = min(max(s.RAMMB, twinMinRAMMB), twinMaxRAMMB)
	s.DelaySec = min(max(s.DelaySec, 0), twinMaxDelaySec)
	s.Nick, s.Server = strings.TrimSpace(s.Nick), strings.TrimSpace(s.Server)
	return s
}

var twinNickRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)

// twinNick складає нік твінка з шаблону. Без {num} номер дописується в кінець.
func twinNick(pattern string, num int) (string, error) {
	n := strconv.Itoa(num)
	nick := strings.ReplaceAll(pattern, "{num}", n)
	if !strings.Contains(pattern, "{num}") {
		nick = pattern + n
	}
	if !twinNickRe.MatchString(nick) {
		return "", fmt.Errorf("нік «%s» не підходить: потрібно 3–16 латинських літер, цифр або _", nick)
	}
	return nick, nil
}

// checkTwinServer перевіряє адресу сервера: вона потрапляє в аргументи гри.
func checkTwinServer(addr string) error {
	if addr == "" {
		return errors.New("вкажіть сервер, на який зайдуть твінки")
	}
	if len(addr) > 255 || strings.HasPrefix(addr, "-") || strings.ContainsAny(addr, " \r\n\t\"'/\\@") {
		return errors.New("некоректна адреса сервера")
	}
	return nil
}

// SaveTwinSettings зберігає налаштування твінків збірки.
func (a *App) SaveTwinSettings(packID string, s TwinSettings) (TwinsView, error) {
	if _, ok := a.findPack(packID); !ok {
		return TwinsView{}, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	s = clampTwinSettings(s)
	if err := os.MkdirAll(a.twinsPackDir(packID), 0o755); err != nil {
		return TwinsView{}, err
	}
	if err := atomicfile.WriteJSONAtomic(a.twinSettingsPath(packID), s); err != nil {
		return TwinsView{}, err
	}
	return a.GetTwins(packID), nil
}

// GetTwins повертає налаштування й стан твінків збірки.
func (a *App) GetTwins(packID string) TwinsView {
	s := a.loadTwinSettings(packID)
	v := TwinsView{Settings: s, Twins: []TwinView{}, WindowControl: twinWindowControl}
	twinsMu.Lock()
	defer twinsMu.Unlock()
	g := twinGroupLocked(packID)
	for num := 1; num <= twinMaxCount; num++ {
		t := g.twins[num]
		if num > s.Count && (t == nil || !t.alive()) {
			continue
		}
		if t == nil || (!t.alive() && !t.want) {
			nick, _ := twinNick(s.Nick, num)
			tv := TwinView{Num: num, Nick: nick, Status: twinStopped, Visible: s.ShowWindow}
			if t != nil {
				tv.Status, tv.Message = t.status, t.message
			}
			v.Twins = append(v.Twins, tv)
			continue
		}
		tv := TwinView{Num: num, Nick: t.nick, Status: t.status, Message: t.message, Visible: t.visible}
		if t.alive() && !t.started.IsZero() {
			tv.StartedAt = t.started.UnixMilli()
		}
		v.Twins = append(v.Twins, tv)
	}
	return v
}

// GetTwinLog повертає останні рядки консолі твінка.
func (a *App) GetTwinLog(packID string, num int) []model.ConsoleLine {
	twinsMu.Lock()
	t := twinGroupLocked(packID).twins[num]
	twinsMu.Unlock()
	if t == nil || t.buf == nil {
		return []model.ConsoleLine{}
	}
	return t.buf.Recent(400)
}

func (a *App) emitTwins(packID string) { a.emit("twins:changed", packID) }

// setTwinStatus змінює стан твінка й сповіщає інтерфейс.
func (a *App) setTwinStatus(packID string, t *twin, status, message string) {
	twinsMu.Lock()
	changed := t.status != status || t.message != message
	t.status, t.message = status, message
	twinsMu.Unlock()
	if changed {
		a.emitTwins(packID)
	}
}

// StartTwins запускає всіх твінків, які ще не працюють.
func (a *App) StartTwins(packID string) error {
	s := a.loadTwinSettings(packID)
	nums := make([]int, 0, s.Count)
	for n := 1; n <= s.Count; n++ {
		nums = append(nums, n)
	}
	return a.queueTwins(packID, s, nums)
}

// StartTwin запускає одного твінка.
func (a *App) StartTwin(packID string, num int) error {
	return a.queueTwins(packID, a.loadTwinSettings(packID), []int{num})
}

func (a *App) queueTwins(packID string, s TwinSettings, nums []int) error {
	if err := checkTwinServer(s.Server); err != nil {
		return err
	}
	nicks := map[int]string{}
	for _, n := range nums {
		if n < 1 || n > twinMaxCount {
			return fmt.Errorf("немає твінка з номером %d", n)
		}
		nick, err := twinNick(s.Nick, n)
		if err != nil {
			return err
		}
		nicks[n] = nick
	}
	if err := a.checkTwinsAllowed(packID); err != nil {
		return err
	}

	twinsMu.Lock()
	if twinsQuit {
		twinsMu.Unlock()
		return errors.New("лаунчер завершує роботу")
	}
	g := twinGroupLocked(packID)
	var queue []*twin
	for _, n := range nums {
		if t := g.twins[n]; t != nil && (t.alive() || t.want) {
			continue
		}
		t := &twin{num: n, nick: nicks[n], status: twinWaiting, visible: s.ShowWindow || !twinWindowControl,
			want: true, buf: console.NewBuffer(twinLogLines)}
		g.twins[n] = t
		queue = append(queue, t)
	}
	twinsMu.Unlock()
	if len(queue) == 0 {
		return nil
	}
	a.emitTwins(packID)
	go func() {
		defer crashguard.Recover("runTwinQueue")
		a.runTwinQueue(packID, g, s, queue)
	}()
	return nil
}

// checkTwinsAllowed — чи можна зараз запускати твінків цієї збірки.
func (a *App) checkTwinsAllowed(packID string) error {
	build, err := a.resolveLaunchBuild(packID)
	if err != nil {
		return err
	}
	if err := a.shareLockErr("build", packID); err != nil {
		return err
	}
	if on, _ := a.sandboxWanted(packID, a.launchConfig(packID, build)); on {
		return errors.New("твінки не працюють у пісочниці. Вимкніть її для цієї збірки")
	}
	if build.IsShaurma {
		if _, err := os.Stat(a.gameDir(packID)); err != nil {
			return errors.New("спершу встановіть збірку")
		}
	}
	return nil
}

func twinWanted(t *twin) bool {
	twinsMu.Lock()
	defer twinsMu.Unlock()
	return t.want && !twinsQuit
}

// failTwin завершує твінка, який не запустився.
func (a *App) failTwin(packID string, t *twin, err error) {
	twinsMu.Lock()
	t.want = false
	if t.status != twinStopped {
		t.status, t.message = twinFailed, err.Error()
	}
	twinsMu.Unlock()
	t.buf.AppendLevel(console.LevelError, err.Error())
	a.emitTwins(packID)
}

// runTwinQueue готує збірку один раз і запускає твінків по черзі з паузою.
func (a *App) runTwinQueue(packID string, g *twinGroup, s TwinSettings, queue []*twin) {
	g.launchMu.Lock()
	defer g.launchMu.Unlock()
	var plan *twinPlan
	launched := false
	for _, t := range queue {
		if launched {
			for until := time.Now().Add(time.Duration(s.DelaySec) * time.Second); time.Now().Before(until) && twinWanted(t); {
				time.Sleep(200 * time.Millisecond)
			}
		}
		if !twinWanted(t) {
			continue
		}
		if plan == nil {
			p, err := a.prepareTwins(packID, func(msg string) {
				if twinWanted(t) {
					a.setTwinStatus(packID, t, twinStarting, msg)
				}
			})
			if err != nil {
				for _, rest := range queue {
					if twinWanted(rest) {
						a.failTwin(packID, rest, err)
					}
				}
				return
			}
			plan = p
		}
		if !twinWanted(t) {
			continue
		}
		a.setTwinStatus(packID, t, twinStarting, "")
		if err := a.launchTwin(packID, plan, s, t); err != nil {
			a.failTwin(packID, t, err)
			continue
		}
		launched = true
	}
}

// twinPlan — спільне для всіх твінків: версія гри, Java й аргументи збірки.
type twinPlan struct {
	build    *launchBuild
	java     string
	version  string
	vjson    *minecraft.VersionJSON
	packArgs []string
	env      string
}

// prepareTwins оновлює файли збірки, якщо вона вільна, і встановлює потрібні Java та версію гри.
func (a *App) prepareTwins(packID string, report func(string)) (*twinPlan, error) {
	packCareMu.RLock()
	defer packCareMu.RUnlock()
	build, err := a.resolveLaunchBuild(packID)
	if err != nil {
		return nil, err
	}
	if !build.IsShaurma && a.sessionsM.RunningOnBuild(packID) == nil {
		report("Перевірка модів")
		modSourcesMu.Lock()
		a.applyPendingMods(packID)
		a.syncPackSources(packID, nil)
		modSourcesMu.Unlock()
		if p, ok := a.customPacks.Get(packID); ok && p.Multi != nil {
			a.syncShared(p.Multi.Group)
			if _, err := a.assembleVariant(packID, func(int, int, string) {}); err != nil {
				return nil, err
			}
		}
	}

	settings, icfg := a.cfg.GetSettings(), a.launchConfig(packID, build)
	javaPath := settings.JavaPath
	if build.UseSeparateJava && build.JavaPath != "" {
		javaPath = build.JavaPath
	} else if icfg.UseSeparateJava && icfg.JavaPathOverride != "" {
		javaPath = icfg.JavaPathOverride
	}
	javaDir, managed := javaPath, a.isLauncherManagedJava(javaPath)
	ensureJava := func(major int, component string) (string, error) {
		inst := a.javaInst
		if javaDir != "" && javaDir != a.cfg.JavaDir() {
			inst = java.NewInstaller(javaDir)
		}
		return inst.EnsureShared(a.javaProviderFor(packID), major, component,
			func(p java.Progress) { report(p.Message) }, func() bool { return false })
	}
	major := java.RecommendedMajor(build.MCVersion)
	if managed {
		if javaPath, err = ensureJava(major, ""); err != nil {
			return nil, fmt.Errorf("Java %d: %w", major, err)
		}
	} else {
		javaPath = a.cfg.ResolveJavaExe(javaPath)
	}

	report("Перевірка гри")
	version, vjson, err := a.inst.EnsureGame(build.Loader, build.MCVersion, build.LoaderVersion, javaPath,
		func(p minecraft.InstallProgress) { report(p.Message) }, func() bool { return false })
	if err != nil {
		return nil, fmt.Errorf("встановлення гри: %w", err)
	}
	mcDir := filepath.Join(a.cfg.Dir(), "minecraft")
	if real := minecraft.EffectiveJavaMajor(vjson, mcDir); managed && real > 0 && real != major {
		if javaPath, err = ensureJava(real, minecraft.EffectiveJavaComponent(vjson, mcDir)); err != nil {
			return nil, fmt.Errorf("Java %d: %w", real, err)
		}
	}
	packArgs, _ := jvmargs.FilterPack(build.LaunchArgs)
	return &twinPlan{build: build, java: javaPath, version: version, vjson: vjson,
		packArgs: twinPackArgs(packArgs), env: strOverride(settings.EnvVars, icfg.EnvVarsOverride)}, nil
}

// twinPackArgs прибирає з аргументів збірки налаштування пам'яті й збирача сміття: у твінків вони свої.
func twinPackArgs(args []string) []string {
	var out []string
	for _, x := range args {
		if !strings.HasPrefix(x, "-X") {
			out = append(out, x)
		}
	}
	return out
}

// twinJavaArgs — економний режим JVM: твінку важливі мало пам'яті й швидкий старт, а не частота кадрів.
const twinJavaArgs = "-XX:+UseSerialGC -XX:TieredStopAtLevel=1"

// launchTwin запускає процес гри одного твінка й реєструє його сесію.
func (a *App) launchTwin(packID string, plan *twinPlan, s TwinSettings, t *twin) error {
	packCareMu.RLock()
	defer packCareMu.RUnlock()
	acc, err := a.pirate.Login(t.nick)
	if err != nil {
		return err
	}
	acc.ID = "twin-" + strconv.Itoa(t.num)
	dir := filepath.Join(a.twinsPackDir(packID), strconv.Itoa(t.num))
	twinsMu.Lock()
	visible := t.visible
	twinsMu.Unlock()
	if err := prepareTwinDir(a.gameDir(packID), dir, visible); err != nil {
		return fmt.Errorf("профіль твінка: %w", err)
	}

	jvm := offlineMultiplayerJVMArgs(*acc, plan.build.MCVersion, nil)
	jvm = append(jvm, netproxy.JVMArgs()...)
	if !visible {
		jvm = append(jvm, "-Dfml.earlyprogresswindow=false")
	}

	l := minecraft.NewLauncher()
	done := make(chan struct{})
	l.SetOutputHandler(func(line string) {
		t.buf.Append(line)
		a.noteTwinLine(packID, t, line)
	})
	l.SetExitHandler(func(code int) { a.twinExited(packID, acc.ID, t, code, done) })
	if err := a.sessionsM.Start(&sessions.Session{AccountID: acc.ID, BuildID: packID, AccountName: t.nick,
		BuildName: plan.build.Name, Launcher: l}); err != nil {
		return err
	}
	twinsMu.Lock()
	t.launcher, t.done, t.started = l, done, time.Now()
	twinsMu.Unlock()
	err = l.Launch(minecraft.LaunchConfig{
		Instance: model.Instance{ID: packID, Name: plan.build.Name, MCVersion: plan.version, Loader: plan.build.Loader,
			LoaderVersion: plan.build.LoaderVersion, IsShaurma: plan.build.IsShaurma},
		JavaPath: plan.java, MaxRAM: s.RAMMB, MinRAM: 256, JavaArgs: twinJavaArgs,
		ExtraJVMArgs: jvm, PackArgs: plan.packArgs, Account: *acc,
		GameDir: dir, MinecraftDir: filepath.Join(a.cfg.Dir(), "minecraft"), VersionJSON: plan.vjson,
		WindowWidth: 640, WindowHeight: 360, EnvVars: plan.env,
		AutoJoinType: "server", AutoJoinServer: s.Server,
	})
	if err != nil {
		a.sessionsM.Remove(acc.ID, packID)
		twinsMu.Lock()
		t.launcher = nil
		twinsMu.Unlock()
		return err
	}
	a.sessionsM.Recheck()
	pid := l.PID()
	twinsMu.Lock()
	t.pid = pid
	stop := !t.want || twinsQuit
	if t.status == twinStarting {
		t.status = twinLoading
	}
	twinsMu.Unlock()
	a.saveTwinPIDs()
	a.emitTwins(packID)
	if stop {
		_ = l.Stop()
	}
	if twinWindowControl {
		go func() {
			defer crashguard.Recover("keepTwinWindow")
			keepTwinWindow(t, pid, done)
		}()
	}
	return nil
}

// keepTwinWindow ховає вікна твінка, поки він має працювати без вікна. Гра створює вікно не одразу
// й може перестворити його, тому перевірка триває весь час роботи.
func keepTwinWindow(t *twin, pid int, done <-chan struct{}) {
	began := time.Now()
	for {
		wait := 100 * time.Millisecond
		if time.Since(began) > 3*time.Minute {
			wait = time.Second
		}
		select {
		case <-done:
			forgetTwinWindow(pid)
			return
		case <-time.After(wait):
		}
		twinsMu.Lock()
		if !t.visible && t.alive() {
			setTwinWindow(pid, false)
		}
		twinsMu.Unlock()
	}
}

// SetTwinVisible показує або ховає вікно запущеного твінка.
func (a *App) SetTwinVisible(packID string, num int, visible bool) error {
	if !twinWindowControl {
		return errors.New("у цій системі вікно твінка не можна сховати")
	}
	twinsMu.Lock()
	t := twinGroupLocked(packID).twins[num]
	if t == nil || !t.alive() {
		twinsMu.Unlock()
		return errors.New("твінок не запущений")
	}
	t.visible = visible
	setTwinWindow(t.pid, visible)
	twinsMu.Unlock()
	a.emitTwins(packID)
	return nil
}

var twinAdvancementsRe = regexp.MustCompile(`Loaded \d+ advancements`)

// twinStatusFromLine визначає новий стан твінка за рядком консолі гри. Порожній стан — без змін.
func twinStatusFromLine(cur, line string) (status, message string) {
	switch {
	case strings.Contains(line, "java.lang.OutOfMemoryError"):
		return cur, "Не вистачає пам'яті: дайте твінкам більше"
	case cur == twinStopping || cur == twinStopped || cur == twinFailed:
		return "", ""
	case strings.Contains(line, "Couldn't connect to server"):
		return twinKicked, "Сервер не відповідає"
	case strings.Contains(line, "Client disconnected with reason: "):
		_, reason, _ := strings.Cut(line, "Client disconnected with reason: ")
		return twinKicked, strings.TrimSpace(reason)
	case strings.Contains(line, "Connecting to ") && !strings.Contains(line, "[CHAT]"):
		return twinConnecting, ""
	case cur == twinConnecting && (twinAdvancementsRe.MatchString(line) || strings.Contains(line, "[CHAT]")):
		return twinOnline, ""
	}
	return "", ""
}

func (a *App) noteTwinLine(packID string, t *twin, line string) {
	twinsMu.Lock()
	cur := t.status
	twinsMu.Unlock()
	if status, msg := twinStatusFromLine(cur, line); status != "" {
		a.setTwinStatus(packID, t, status, msg)
	}
}

// twinExited прибирає сесію твінка після завершення його процесу.
func (a *App) twinExited(packID, accID string, t *twin, code int, done chan struct{}) {
	a.sessionsM.Remove(accID, packID)
	twinsMu.Lock()
	byUser := !t.want
	t.want, t.launcher, t.pid = false, nil, 0
	if byUser || code == 0 {
		t.status, t.message = twinStopped, ""
	} else {
		if t.message == "" {
			t.message = fmt.Sprintf("Гра закрилася з кодом %d", code)
		}
		t.status = twinFailed
	}
	twinsMu.Unlock()
	close(done)
	a.saveTwinPIDs()
	a.finishModsAfterExit(packID)
	a.emitTwins(packID)
}

// StopTwin зупиняє одного твінка або прибирає його з черги запуску.
func (a *App) StopTwin(packID string, num int) error {
	twinsMu.Lock()
	t := twinGroupLocked(packID).twins[num]
	twinsMu.Unlock()
	if t != nil {
		a.stopTwin(t)
		a.emitTwins(packID)
	}
	return nil
}

// stopTwin просить твінка завершитися; якщо він не закрився за 8 секунд, завершує процес примусово.
func (a *App) stopTwin(t *twin) {
	twinsMu.Lock()
	t.want = false
	l, pid, done := t.launcher, t.pid, t.done
	if l == nil {
		if t.status != twinFailed {
			t.status, t.message = twinStopped, ""
		}
		twinsMu.Unlock()
		return
	}
	t.status, t.message = twinStopping, ""
	twinsMu.Unlock()
	_ = l.Stop()
	go func() {
		defer crashguard.Recover("stopTwin")
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			killProcess(pid)
		}
	}()
}

// StopTwins зупиняє всіх твінків збірки.
func (a *App) StopTwins(packID string) error {
	twinsMu.Lock()
	var list []*twin
	for _, t := range twinGroupLocked(packID).twins {
		list = append(list, t)
	}
	twinsMu.Unlock()
	for _, t := range list {
		a.stopTwin(t)
	}
	a.emitTwins(packID)
	return nil
}

// RestartTwin перезапускає одного твінка з поточними налаштуваннями.
func (a *App) RestartTwin(packID string, num int) error { return a.restartTwins(packID, []int{num}) }

// RestartTwins перезапускає всіх твінків, які зараз працюють.
func (a *App) RestartTwins(packID string) error {
	twinsMu.Lock()
	var nums []int
	for n := 1; n <= twinMaxCount; n++ {
		if t := twinGroupLocked(packID).twins[n]; t != nil && t.alive() {
			nums = append(nums, n)
		}
	}
	twinsMu.Unlock()
	return a.restartTwins(packID, nums)
}

func (a *App) restartTwins(packID string, nums []int) error {
	s := a.loadTwinSettings(packID)
	if err := checkTwinServer(s.Server); err != nil {
		return err
	}
	var waits []chan struct{}
	for _, n := range nums {
		twinsMu.Lock()
		t := twinGroupLocked(packID).twins[n]
		if t != nil && t.alive() {
			waits = append(waits, t.done)
		}
		twinsMu.Unlock()
		if t != nil {
			a.stopTwin(t)
		}
	}
	a.emitTwins(packID)
	deadline := time.After(20 * time.Second)
	for _, w := range waits {
		select {
		case <-w:
		case <-deadline:
			return errors.New("твінок не закрився вчасно, спробуйте ще раз")
		}
	}
	return a.queueTwins(packID, s, nums)
}

// twinProcess — запущений твінок на диску: PID і час створення процесу, щоб не сплутати його з чужим.
type twinProcess struct {
	PID   int   `json:"pid"`
	Stamp int64 `json:"stamp"`
}

func (a *App) twinPIDsPath() string { return filepath.Join(a.twinsRoot(), "running.json") }

var twinPIDsMu sync.Mutex

func (a *App) saveTwinPIDs() {
	twinPIDsMu.Lock()
	defer twinPIDsMu.Unlock()
	twinsMu.Lock()
	var list []twinProcess
	for _, g := range twinGroups {
		for _, t := range g.twins {
			if t.pid > 0 {
				list = append(list, twinProcess{PID: t.pid, Stamp: processStamp(t.pid)})
			}
		}
	}
	twinsMu.Unlock()
	if len(list) == 0 {
		_ = os.Remove(a.twinPIDsPath())
		return
	}
	if err := atomicfile.WriteJSONAtomic(a.twinPIDsPath(), list); err != nil {
		launchlog.Component("Twins").Warn("список процесів не збережено: %v", err)
	}
}

// stopLostTwins завершує твінків, які лишилися після аварійного закриття лаунчера: їхні вікна сховані,
// тож гравець сам їх не закриє.
func (a *App) stopLostTwins() {
	data, err := os.ReadFile(a.twinPIDsPath())
	if err != nil {
		return
	}
	var list []twinProcess
	_ = json.Unmarshal(data, &list)
	for _, p := range list {
		if p.Stamp != 0 && processStamp(p.PID) == p.Stamp {
			killProcess(p.PID)
		}
	}
	_ = os.Remove(a.twinPIDsPath())
}

// shutdownTwins зупиняє твінків разом із лаунчером: інакше до їхніх схованих вікон уже не дістатись.
func (a *App) shutdownTwins() {
	twinsMu.Lock()
	twinsQuit = true
	var pids []int
	for _, g := range twinGroups {
		for _, t := range g.twins {
			t.want = false
			if t.pid > 0 {
				pids = append(pids, t.pid)
			}
		}
	}
	twinsMu.Unlock()
	for _, pid := range pids {
		killProcess(pid)
	}
	if len(pids) > 0 {
		_ = os.Remove(a.twinPIDsPath())
	}
}

// dropTwins прибирає профілі твінків видаленої збірки.
func (a *App) dropTwins(packID string) {
	if packID == "" || filepath.Base(packID) != packID || packID == "." || packID == ".." {
		return
	}
	twinsMu.Lock()
	var waits []chan struct{}
	for _, t := range twinGroupLocked(packID).twins {
		if t.alive() {
			waits = append(waits, t.done)
		}
	}
	twinsMu.Unlock()
	_ = a.StopTwins(packID)
	deadline := time.After(12 * time.Second)
	for _, w := range waits {
		select {
		case <-w:
		case <-deadline:
			return
		}
	}
	_ = os.RemoveAll(a.twinsPackDir(packID))
	twinsMu.Lock()
	delete(twinGroups, packID)
	twinsMu.Unlock()
}
