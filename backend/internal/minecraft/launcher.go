package minecraft

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"shaurma-gameprocess/sandbox"
	"runtime"
	"shaurma-launcher-backend/internal/crashguard"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-gameprocess"
	"shaurma-launcher-backend/internal/childenv"
	"shaurma-launcher-backend/internal/model"
)

type Launcher struct {
	mu           sync.Mutex
	process      *os.Process
	running      bool
	instance     string
	startAt      time.Time
	resolvedJava string
	launchArgs   string
	onOutput     func(line string)
	onExit       func(exitCode int)
	onFinish     func()
	onPlaytime   func(instanceID string, seconds int64, startedAt time.Time)
	pendingExit  *procExit
	gameModePID  int
	adopted      bool
}

func NewLauncher() *Launcher {
	return &Launcher{}
}

func (l *Launcher) SetOutputHandler(f func(string)) { l.onOutput = f }
func (l *Launcher) SetExitHandler(f func(int))      { l.onExit = f }

// OnFinish — дія після завершення гри незалежно від коду виходу.
func (l *Launcher) OnFinish(f func()) { l.onFinish = f }

// SetPlaytimeHandler реєструє обробник запису ігрового часу.
func (l *Launcher) SetPlaytimeHandler(f func(instanceID string, seconds int64, startedAt time.Time)) {
	l.onPlaytime = f
}

type LaunchConfig struct {
	Instance     model.Instance
	JavaPath     string
	MaxRAM       int
	MinRAM       int
	JavaArgs     string
	ExtraJVMArgs []string
	Account      model.Account
	GameDir      string
	MinecraftDir string
	VersionJSON  *VersionJSON
	MainClass    string
	SaveLogs     bool

	Fullscreen   bool
	WindowWidth  int
	WindowHeight int

	DedicatedGPU bool

	PreLaunchCommand string
	WrapperCommand   string
	PostExitCommand  string
	EnvVars          string

	AutoJoinType   string
	AutoJoinWorld  string
	AutoJoinServer string

	PackArgs []string

	LinuxPerf LinuxPerf

	// LegacyProxyPort — порт локального проксі для старих версій (скіни, вхід на сервери); 0 — вимкнено.
	LegacyProxyPort int

	// Sandbox — ізольований запуск; nil — звичайний.
	Sandbox *sandbox.Spec

	legacyAssetsDir string // заповнює Launch: virtual/resources-тека асетів старих версій
}

func (l *Launcher) Launch(cfg LaunchConfig) error {
	l.mu.Lock()
	if l.running {
		l.mu.Unlock()
		return fmt.Errorf("already running")
	}
	l.running = true
	l.instance = cfg.Instance.ID
	l.mu.Unlock()

	javaPath := cfg.JavaPath
	if javaPath == "" {
		var err error
		javaPath, err = exec.LookPath("java")
		if err != nil {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return fmt.Errorf("java not found: %w", err)
		}
	}
	if strings.TrimSpace(javaPath) != "" && javaPath != "java" {
		if _, err := os.Stat(javaPath); os.IsNotExist(err) {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return fmt.Errorf("java not found at %s", javaPath)
		}
	}

	if cfg.DedicatedGPU {
		if err := setDedicatedGPU(javaPath); err != nil {
			l.log(fmt.Sprintf("dedicated GPU: %v", err))
		}
	}

	ram := cfg.MaxRAM
	if ram < 1024 {
		ram = 2048
	}

	mcBase := cfg.MinecraftDir
	if mcBase == "" {
		mcBase = cfg.GameDir
	}
	assetsDir := filepath.Join(mcBase, "assets")

	versionName := cfg.Instance.MCVersion + "-Shaurma"
	if cfg.VersionJSON != nil && cfg.VersionJSON.ID != "" {
		versionName = cfg.VersionJSON.ID
	}
	nativesDir := filepath.Join(mcBase, "versions", versionName, "natives")
	os.MkdirAll(nativesDir, 0755)
	if cfg.Sandbox != nil {
		own, err := sandboxNatives(nativesDir, cfg.Sandbox.Home, versionName)
		if err != nil {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return fmt.Errorf("sandbox natives: %w", err)
		}
		nativesDir = own
	}

	versionForClasspath := ""

	if chainUsesBootstrap(versionChain(cfg.VersionJSON, mcBase)) {
		if err := ensureLoaderClientJar(mcBase, cfg.VersionJSON); err != nil {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return err
		}
		if cfg.VersionJSON != nil && cfg.VersionJSON.ID != "" {
			versionForClasspath = cfg.VersionJSON.ID
		}
	}
	cp := BuildClassPath(mcBase, cfg.VersionJSON, versionForClasspath)

	if cfg.VersionJSON != nil {
		idLower := strings.ToLower(cfg.VersionJSON.ID)
		if strings.Contains(idLower, "fabric") || strings.Contains(idLower, "quilt") {
			for _, warn := range DetectFabricLibraryConflicts(mcBase, cfg.VersionJSON) {
				l.log("УВАГА: " + warn)
			}
		}
	}

	mainClass := cfg.MainClass
	if mainClass == "" && cfg.VersionJSON != nil {
		mainClass = cfg.VersionJSON.MainClass
	}
	if mainClass == "" {
		mainClass = "net.minecraft.client.main.Main"
	}

	assetIndex := cfg.Instance.MCVersion
	for _, v := range versionChain(cfg.VersionJSON, mcBase) {
		if v.Assets != "" {
			assetIndex = v.Assets
			break
		}
	}
	if dir, err := prepareLegacyAssets(mcBase, assetIndex, cfg.GameDir); err != nil {
		l.log("УВАГА: асети старої версії: " + err.Error())
	} else if dir != "" {
		cfg.legacyAssetsDir = dir
	}
	gameAssetsDir := assetsDir
	if cfg.legacyAssetsDir != "" {
		gameAssetsDir = cfg.legacyAssetsDir
	}

	width, height := cfg.WindowWidth, cfg.WindowHeight
	if width <= 0 {
		width = 854
	}
	if height <= 0 {
		height = 480
	}

	minRAM := cfg.MinRAM
	if minRAM <= 0 {
		minRAM = ram / 2
	}
	if minRAM > ram {
		minRAM = ram
	}
	args := []string{
		fmt.Sprintf("-Xms%dM", minRAM),
		fmt.Sprintf("-Xmx%dM", ram),
	}
	// UTF-8 для консолі: інакше Java на Windows пише вивід у cp1251/cp866, і кирилиця в консолі лаунчера — «».
	// Свої аргументи збірки йдуть далі, тож можуть перевизначити ці властивості.
	args = append(args,
		"-Dfile.encoding=UTF-8",
		"-Dstdin.encoding=UTF-8",
		"-Dsun.stdin.encoding=UTF-8",
		"-Dstdout.encoding=UTF-8",
		"-Dsun.stdout.encoding=UTF-8",
		"-Dstderr.encoding=UTF-8",
		"-Dsun.stderr.encoding=UTF-8",
	)
	if cfg.JavaArgs != "" {
		args = append(args, strings.Fields(cfg.JavaArgs)...)
	} else {
		args = append(args,
			"-XX:+UseG1GC",
			"-XX:MaxGCPauseMillis=100",
			"-XX:+UseStringDeduplication",
			"-XX:G1HeapRegionSize=4M",
			"-XX:InitiatingHeapOccupancyPercent=35",
		)
	}
	args = append(args, cfg.ExtraJVMArgs...)
	perf := prepareLinuxPerf(cfg.LinuxPerf, filterOutClassPathEnv(os.Environ()))
	for _, n := range perf.notes {
		l.log("Увімкнено: " + n)
	}
	for _, w := range perf.warnings {
		l.log("УВАГА: " + w)
	}
	args = append(args, perf.jvmArgs...)
	var jsonJVMArgs, jsonGameArgs []string
	if cfg.VersionJSON != nil {
		chain := versionChain(cfg.VersionJSON, mcBase)
		jsonJVMArgs, jsonGameArgs = jsonChainArgs(cfg, mcBase, versionName, nativesDir, assetsDir, assetIndex, width, height, cp, isForgeLike(cfg.Instance.Loader))
		if isForgeLike(cfg.Instance.Loader) && chainUsesBootstrap(chain) {
			args = append(args, forgeModuleOpens()...)
			if isMCVersion21OrHigher(cfg.Instance.MCVersion) {
				args = append(args,
					"--add-opens", "java.base/java.lang=ALL-UNNAMED",
					"--add-opens", "java.base/java.util=ALL-UNNAMED",
					"--add-opens", "java.base/java.lang.reflect=ALL-UNNAMED",
					"--add-opens", "java.base/java.text=ALL-UNNAMED",
					"--add-opens", "java.desktop/java.awt=ALL-UNNAMED",
					"--add-opens", "java.desktop/java.awt.font=ALL-UNNAMED",
				)
			}
		}
		args = append(args, jsonJVMArgs...)
	}
	jvmLike, gameLike := splitPackArgs(cfg.PackArgs)
	if len(jvmLike) > 0 {
		args = append(args, jvmLike...)
	}
	args = append(args,
		"-Djava.library.path="+nativesDir,
		"-Dminecraft.launcher.brand=shaurma-launcher",
		"-Dminecraft.launcher.version=2.0.0",
		"-cp", cp,
		mainClass,
	)
	args = append(args, jsonGameArgs...)
	args = append(args,
		"--username", cfg.Account.Username,
		"--version", versionName,
		"--gameDir", cfg.GameDir,
		"--assetsDir", gameAssetsDir,
		"--assetIndex", assetIndex,
		"--uuid", cfg.Account.UUID,
		"--accessToken", cfg.Account.AccessToken,
		"--userType", "mojang",
		"--versionType", "release",
		"--width", fmt.Sprintf("%d", width),
		"--height", fmt.Sprintf("%d", height),
	)

	if cfg.Account.Type == "microsoft" || strings.Contains(cfg.Account.Type, "msa") {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--userType" {
				args[i+1] = "msa"
				break
			}
		}
	}

	if cfg.Fullscreen {
		args = append(args, "--fullscreen")
	}
	if cfg.LegacyProxyPort > 0 {
		l.log("Стара версія гри: скіни, плащі й вхід на сервери йдуть через сервіси Mojang, що працюють зараз")
	}

	switch cfg.AutoJoinType {
	case "world":
		if w := strings.TrimSpace(cfg.AutoJoinWorld); w != "" {
			args = append(args, "--quickPlaySingleplayer", w)
		}
	case "server":
		if s := strings.TrimSpace(cfg.AutoJoinServer); s != "" {
			args = append(args, serverJoinArgs(gameVersionOf(cfg, mcBase), s)...)
		}
	}

	if len(gameLike) > 0 {
		args = append(args, gameLike...)
	}

	env := gameEnv(cfg, javaPath, args, perf.env)

	if strings.TrimSpace(cfg.PreLaunchCommand) != "" {
		if err := runShellCommand(cfg.PreLaunchCommand, env, filepath.Dir(cfg.GameDir)); err != nil {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return fmt.Errorf("pre-launch command: %w", err)
		}
	}

	if isForgeLike(cfg.Instance.Loader) {
		cmd, err := l.startWithRetry(javaPath, args, cfg, perf.env, 2)
		if err != nil {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return err
		}
		l.finishLaunch(cmd, cfg, javaPath, args)
		return nil
	}

	proc, err := startGame(cfg, javaPath, args, env)
	if err != nil {
		l.mu.Lock()
		l.running = false
		l.mu.Unlock()
		return err
	}

	l.finishLaunch(proc, cfg, javaPath, args)
	return nil
}

// startGame запускає процес гри: звичайний, через обгортку або в пісочниці.
func startGame(cfg LaunchConfig, javaPath string, args, env []string) (*os.Process, error) {
	argDir := ""
	if cfg.Sandbox != nil { // спільну тимчасову теку пісочниця не бачить
		argDir = cfg.Sandbox.Home
		if err := os.MkdirAll(argDir, 0o755); err != nil {
			return nil, fmt.Errorf("sandbox home: %w", err)
		}
	}
	if cfg.Sandbox != nil {
		args = append([]string{"-Duser.home=" + argDir}, args...)
	}
	cmdArgs, cleanupArgs := prepareJavaCommandArgs(javaPath, args, argDir)
	var cmd *exec.Cmd
	if strings.TrimSpace(cfg.WrapperCommand) != "" {
		cmd = wrappedCommand(cfg.WrapperCommand, javaPath, cmdArgs)
	} else {
		cmd = exec.Command(javaPath, cmdArgs...)
	}
	cmd.Dir = cfg.GameDir
	cmd.Env = env
	hideConsoleWindow(cmd)

	logFile, err := attachConsoleLog(cmd, cfg.GameDir)
	if err != nil {
		cleanupArgs()
		return nil, fmt.Errorf("console log: %w", err)
	}
	defer logFile.Close()
	var proc *os.Process
	if cfg.Sandbox != nil {
		spec := *cfg.Sandbox
		spec.Exe, spec.Args, spec.Dir, spec.Log = javaPath, cmdArgs, cfg.GameDir, logFile
		spec.Env = sandbox.FilterEnv(env, ownEnvNames(env))
		spec.ReadOnly = append(append([]string{}, spec.ReadOnly...), filepath.Dir(filepath.Dir(javaPath)))
		proc, err = sandbox.Start(spec)
	} else {
		proc, err = gameprocess.Start(cmd, nil, logFile)
	}
	if err != nil {
		cleanupArgs()
		return nil, fmt.Errorf("start failed: %w", err)
	}
	cleanupArgFileLater(cleanupArgs)
	return proc, nil
}

// ownEnvNames — змінні, які додав лаунчер або гравець; системних серед них немає.
func ownEnvNames(env []string) map[string]bool {
	system := map[string]bool{}
	for _, kv := range os.Environ() {
		system[kv] = true
	}
	own := map[string]bool{}
	for _, kv := range env {
		if k, _, ok := strings.Cut(kv, "="); ok && !system[kv] {
			own[k] = true
		}
	}
	return own
}

// attachConsoleLog створює консольний лог-файл збірки і підключає його як stdout+stderr дочірнього процесу.
func attachConsoleLog(cmd *exec.Cmd, gameDir string) (*os.File, error) {
	f, err := openConsoleLog(gameDir)
	if err != nil {
		return nil, err
	}
	cmd.Stdout = f
	cmd.Stderr = f
	return f, nil
}

// finishLaunch підключає читання виводу процесу і запускає очікування завершення.
func (l *Launcher) finishLaunch(proc *os.Process, cfg LaunchConfig, javaPath string, args []string) {
	l.mu.Lock()
	l.process = proc
	l.startAt = time.Now()
	l.resolvedJava = javaPath
	l.launchArgs = strings.Join(redactArgs(args), " ")
	l.mu.Unlock()

	l.mu.Lock()
	pe := l.pendingExit
	l.pendingExit = nil
	l.mu.Unlock()
	if pe == nil {
		pe = newProcExit(proc)
	}
	if cfg.LinuxPerf.GameMode && runtime.GOOS == "linux" {
		if err := registerGameMode(proc.Pid); err != nil {
			l.log("УВАГА: " + err.Error())
		} else {
			l.mu.Lock()
			l.gameModePID = proc.Pid
			l.mu.Unlock()
			l.log("Увімкнено: GameMode")
		}
	}

	tailStop := make(chan struct{})
	tailDone := make(chan struct{})
	go func() {
		defer crashguard.Recover("finishLaunch")
		defer close(tailDone)
		l.tailConsole(cfg, tailStop)
	}()

	{
		_f, _a0, _a1, _a2, _a3 := l.waitExit, pe, cfg, tailStop, tailDone
		go func() {
			defer crashguard.Recover("l.waitExit")
			_f(_a0, _a1, _a2, _a3)
		}()
	}
}

// tailConsole — ядро читання виводу гри з консольного лог-файлу.
func (l *Launcher) tailConsole(cfg LaunchConfig, stop <-chan struct{}) {
	var latest *os.File
	if cfg.SaveLogs {
		p := filepath.Join(cfg.GameDir, "logs", "latest.log")
		os.MkdirAll(filepath.Dir(p), 0o755)
		if f, err := os.Create(p); err == nil {
			latest = f
			defer f.Close()
		}
	}
	_ = TailFile(ConsoleLogPath(cfg.GameDir), 2*time.Second, stop, func(line string) {
		if latest != nil {
			latest.WriteString(line + "\n")
		}
		if l.onOutput != nil {
			l.onOutput(line)
		}
	})
}

// startWithRetry запускає Forge/NeoForge і, якщо JVM одразу завершилась через невідомий аргумент, пробує без нього.
func (l *Launcher) startWithRetry(javaPath string, args []string, cfg LaunchConfig, perfEnv []string, retriesLeft int) (*os.Process, error) {
	if retriesLeft <= 0 {
		return nil, fmt.Errorf("JVM не змогла запуститись після кількох спроб — несумісні JVM аргументи")
	}

	proc, err := startGame(cfg, javaPath, args, gameEnv(cfg, javaPath, args, perfEnv))
	if err != nil {
		return nil, err
	}

	pe := newProcExit(proc)

	exitedEarly := false
	select {
	case <-pe.done:
		exitedEarly = true
	case <-time.After(1500 * time.Millisecond):
	}

	unrecognized := false
	if exitedEarly {
		if data, rerr := os.ReadFile(ConsoleLogPath(cfg.GameDir)); rerr == nil {
			early := string(data)
			unrecognized = strings.Contains(early, "Unrecognized option") ||
				strings.Contains(early, "Unsupported") ||
				strings.Contains(early, "Could not create the Java Virtual Machine")
		}
	}

	if unrecognized {
		l.log(fmt.Sprintf("JVM не розпізнала аргументи, пробуємо без проблемних флагів (лишилось спроб: %d)", retriesLeft-1))
		var filtered []string
		for _, a := range args {
			if strings.Contains(a, "sun-misc-unsafe-memory-access") ||
				strings.Contains(a, "--enable-native-access") ||
				strings.Contains(a, "--patch-module") {
				l.log("Видаляємо проблемний JVM аргумент: " + a)
				continue
			}
			filtered = append(filtered, a)
		}
		return l.startWithRetry(javaPath, filtered, cfg, perfEnv, retriesLeft-1)
	}

	l.mu.Lock()
	l.pendingExit = pe
	l.mu.Unlock()
	return proc, nil
}

// log передає діагностичне повідомлення в консоль гри (onOutput), якщо обробник підключено.
func (l *Launcher) log(msg string) {
	if l.onOutput != nil {
		l.onOutput("[launcher] " + msg)
	}
}

func (l *Launcher) waitExit(pe *procExit, cfg LaunchConfig, tailStop chan struct{}, tailDone <-chan struct{}) {
	<-pe.done
	exitCode := pe.code
	if l.onFinish != nil {
		l.onFinish()
	}
	l.mu.Lock()
	gmPID := l.gameModePID
	l.gameModePID = 0
	l.mu.Unlock()
	if gmPID > 0 {
		_ = unregisterGameMode(gmPID)
	}

	close(tailStop)
	select {
	case <-tailDone:
	case <-time.After(3 * time.Second):
	}

	if l.onPlaytime != nil && !l.startAt.IsZero() {
		secs := int64(time.Since(l.startAt).Seconds())
		l.onPlaytime(l.instance, secs, l.startAt)
	}

	if strings.TrimSpace(cfg.PostExitCommand) != "" {
		env := append(filterOutClassPathEnv(os.Environ()), "MALLOC_ARENA_MAX=4", "SINST_EXIT_CODE="+fmt.Sprintf("%d", exitCode))
		env = appendUserEnv(env, cfg.EnvVars)
		env = append(env,
			"SINST_NAME="+cfg.Instance.Name,
			"SINST_ID="+cfg.Instance.ID,
			"SINST_DIR="+filepath.Dir(cfg.GameDir),
			"SINST_MC_DIR="+cfg.GameDir,
			"SINST_JAVA="+l.resolvedJava,
			"SINST_JAVA_ARGS="+l.launchArgs,
		)
		runShellCommand(cfg.PostExitCommand, env, filepath.Dir(cfg.GameDir))
	}

	l.mu.Lock()
	l.running = false
	l.process = nil
	l.mu.Unlock()
	if l.onExit != nil {
		l.onExit(exitCode)
	}
}

// appendUserEnv додає змінні середовища користувача (KEY=VALUE, по одному в рядку) до env.
func appendUserEnv(env []string, raw string) []string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		if strings.HasPrefix(strings.SplitN(line, "=", 2)[0], "SINST_") {
			continue
		}
		env = append(env, line)
	}
	return env
}

// runShellCommand виконує командний рядок через системну оболонку.
func runShellCommand(command string, env []string, dir string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s (output: %s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (l *Launcher) Stop() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.process == nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		return l.process.Signal(os.Kill)
	}
	return l.process.Signal(os.Interrupt)
}

// forgeModuleOpens — набір --add-opens, які Forge/NeoForge потребує на Java 17+.
func forgeModuleOpens() []string {
	return []string{
		"--add-opens=java.base/java.lang.invoke=ALL-UNNAMED",
		"--add-opens=java.base/java.lang=ALL-UNNAMED",
		"--add-opens=java.base/java.util=ALL-UNNAMED",
		"--add-opens=java.base/java.util.concurrent=ALL-UNNAMED",
		"--add-opens=java.base/java.net=ALL-UNNAMED",
		"--add-opens=java.base/java.io=ALL-UNNAMED",
		"--add-opens=java.base/java.nio=ALL-UNNAMED",
		"--add-opens=java.base/sun.nio.ch=ALL-UNNAMED",
		"--add-opens=java.base/sun.security.util=ALL-UNNAMED",
		"--add-opens=java.base/jdk.internal.reflect=ALL-UNNAMED",
	}
}

// isForgeLike визначає, чи лоадер базується на FML (Forge / NeoForge).
func isForgeLike(loader string) bool {
	l := strings.ToLower(strings.TrimSpace(loader))
	return l == "forge" || l == "neoforge"
}

// forgeSpecEnv повертає FORGE_SPEC=<forgeVersion> для Forge-family профілів.
func forgeSpecEnv(cfg LaunchConfig) []string {
	if cfg.VersionJSON == nil {
		return nil
	}
	if ver := fmlForgeVersion(cfg.VersionJSON); ver != "" {
		return []string{"FORGE_SPEC=" + ver}
	}
	return nil
}

// isMCVersion21OrHigher перевіряє, чи версія Minecraft >= 1.21.
func isMCVersion21OrHigher(mcVersion string) bool {
	mcVersion = strings.TrimSpace(mcVersion)
	if mcVersion == "" {
		return false
	}
	parts := strings.Split(mcVersion, ".")
	if len(parts) < 2 {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	return parts[0] == "1" && minor >= 21
}

// jsonChainArgs повертає JVM- і game-аргументи з усього version.json ланцюга.
func jsonChainArgs(cfg LaunchConfig, mcBase, versionName, nativesDir, assetsDir, assetIndex string, width, height int, cp string, writeClasspath bool) (jvmArgs, gameArgs []string) {
	if cfg.VersionJSON == nil {
		return nil, nil
	}

	cpFile := ""
	if writeClasspath && versionName != "" {
		cpFile = filepath.Join(mcBase, "versions", versionName, versionName+"-classpath.txt")
		cpLines := strings.Split(cp, string(os.PathListSeparator))
		if err := os.MkdirAll(filepath.Dir(cpFile), 0755); err == nil {
			os.WriteFile(cpFile, []byte(strings.Join(cpLines, "\n")), 0644)
		}
	}

	sub := map[string]string{
		"library_directory":   filepath.Join(mcBase, "libraries"),
		"classpath_separator": string(os.PathListSeparator),
		"version_name":        versionName,
		"natives_directory":   nativesDir,
		"launcher_name":       "shaurma-launcher",
		"launcher_version":    "2.0.0",
		"game_directory":      cfg.GameDir,
		"assets_root":         assetsDir,
		"assets_index_name":   assetIndex,
		"auth_player_name":    cfg.Account.Username,
		"auth_uuid":           cfg.Account.UUID,
		"auth_access_token":   cfg.Account.AccessToken,
		"auth_session":        legacySession(cfg.Account),
		"game_assets":         firstNonEmptyArg(cfg.legacyAssetsDir, assetsDir),
		"user_type":           "mojang",
		"version_type":        "release",
		"resolution_width":    fmt.Sprintf("%d", width),
		"resolution_height":   fmt.Sprintf("%d", height),
		"auth_xuid":           "",
		"clientid":            "",
	}
	if cfg.Account.Type == "microsoft" || strings.Contains(cfg.Account.Type, "msa") {
		sub["user_type"] = "msa"
	}

	var rawJ, rawG []string
	argChainSeen := map[string]bool{}
	for cur := cfg.VersionJSON; cur != nil; cur = cur.inheritsFrom(mcBase) {
		if cur.ID == "" || argChainSeen[cur.ID] {
			break
		}
		argChainSeen[cur.ID] = true
		for _, raw := range cur.Arguments.JVM {
			rawJ = append(rawJ, expandJsonArgs(raw)...)
		}
		for _, raw := range cur.Arguments.Game {
			rawG = append(rawG, expandJsonArgs(raw)...)
		}
		if cur.MinecraftArguments != "" {
			rawG = append(rawG, strings.Fields(cur.MinecraftArguments)...)
		}
	}

	seenJ := map[string]bool{}
	for i := 0; i < len(rawJ); i++ {
		s := rawJ[i]
		key := argPairKey(s, rawJ, i)
		if seenJ[key] {
			continue
		}
		seenJ[key] = true
		out, resolved := substituteJsonArg(s, sub)
		if !resolved || out == "" || skipManagedJVMArg(s) {
			continue
		}
		jvmArgs = append(jvmArgs, out)
	}

	seenG := map[string]bool{}
	for i := 0; i < len(rawG); i++ {
		s := rawG[i]
		key := argPairKey(s, rawG, i)
		if seenG[key] {
			continue
		}
		seenG[key] = true
		if skipManagedGameArg(s) {
			if i+1 < len(rawG) && !isFlagToken(rawG[i+1]) {
				seenG[argPairKey(rawG[i+1], rawG, i+1)] = true
				i++
			}
			continue
		}
		out, resolved := substituteJsonArg(s, sub)
		if !resolved {
			continue
		}
		gameArgs = append(gameArgs, out)
	}

	if cpFile != "" {
		jvmArgs = append([]string{"-DlegacyClassPath.file=" + cpFile}, jvmArgs...)
	}
	return jvmArgs, gameArgs
}

// expandJsonArgs розбирає один елемент аргументів version.json.
func expandJsonArgs(raw interface{}) []string {
	switch v := raw.(type) {
	case string:
		return []string{v}
	case map[string]interface{}:
		rules, _ := v["rules"].([]interface{})
		if len(rules) > 0 && !rulesMatch(rules) {
			return nil
		}
		switch val := v["value"].(type) {
		case string:
			return []string{val}
		case []interface{}:
			var out []string
			for _, item := range val {
				if s, ok := item.(string); ok {
					out = append(out, s)
				}
			}
			return out
		}
	}
	return nil
}

// rulesMatch оцінює набір rules version.json проти поточної ОС (семантика Mojang).
func rulesMatch(rules []interface{}) bool {
	matched := false
	include := false
	for _, r := range rules {
		rm, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		if _, hasFeatures := rm["features"]; hasFeatures {
			return false
		}
		if !osRuleMatches(rm) {
			continue
		}
		matched = true
		include = rm["action"] == nil || rm["action"] == "allow"
	}
	return matched && include
}

// osRuleMatches перевіряє збіг os{name,arch} та arch-правила з поточною ОС/архітектурою.
func osRuleMatches(rm map[string]interface{}) bool {
	if osRaw, ok := rm["os"].(map[string]interface{}); ok {
		if name, ok := osRaw["name"].(string); ok && name != "" {
			me := runtime.GOOS
			if me == "darwin" {
				me = "osx"
			}
			if name != me {
				return false
			}
		}
		if arch, ok := osRaw["arch"].(string); ok && arch != "" && !archMatches(arch) {
			return false
		}
		if version, ok := osRaw["version"].(string); ok && version != "" {
			return false
		}
	}
	if arch, ok := rm["arch"].(string); ok && arch != "" && !archMatches(arch) {
		return false
	}
	return true
}

// archMatches зіставляє ім'я архітектури з rules (x86/x86_64/arm/arm64) з runtime.GOARCH.
func archMatches(arch string) bool {
	switch runtime.GOARCH {
	case "amd64":
		return arch == "x86_64"
	case "386":
		return arch == "x86"
	case "arm64":
		return arch == "arm64" || arch == "aarch64"
	case "arm":
		return arch == "arm"
	}
	return false
}

// isFlagToken — рядок, що виглядає як JVM/CLI-флаг (починається з "-").
func isFlagToken(s string) bool {
	return len(s) > 0 && s[0] == '-'
}

// splitPackArgs розділяє аргументи збірки на JVM-подібні та game-подібні.
func splitPackArgs(packArgs []string) (jvmLike, gameLike []string) {
	for _, a := range packArgs {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if isJvmLikeArg(a) {
			jvmLike = append(jvmLike, a)
		} else {
			gameLike = append(gameLike, a)
		}
	}
	return
}

// isJvmLikeArg — чи аргумент схожий на JVM-прапорець.
func isJvmLikeArg(a string) bool {
	for _, p := range []string{"-D", "-X", "-XX", "--add-", "--enable-", "--patch-module", "--limit-modules", "--illegal-access", "--release", "-p", "--module", "--module-path"} {
		if a == p || strings.HasPrefix(a, p) {
			return true
		}
	}
	return false
}

// argPairKey — ключ дедупу для позиції у плоскому списку аргументів.
func argPairKey(s string, list []string, i int) string {
	if isFlagToken(s) && i+1 < len(list) && !isFlagToken(list[i+1]) {
		return s + "\x00" + list[i+1]
	}
	return s
}

// substituteJsonArg підставляє ${placeholders} з sub.
func substituteJsonArg(s string, sub map[string]string) (string, bool) {
	out := s
	for k, v := range sub {
		out = strings.ReplaceAll(out, "${"+k+"}", v)
	}
	if strings.Contains(out, "${") {
		return "", false
	}
	return out, true
}

// gameEnv — середовище процесу гри: очищене системне, перемикачі Linux, змінні користувача і SINST_*.
func gameEnv(cfg LaunchConfig, javaPath string, args, perfEnv []string) []string {
	env := filterOutClassPathEnv(os.Environ())
	env = append(env, "MALLOC_ARENA_MAX=4")
	env = append(env, perfEnv...)
	env = appendUserEnv(env, cfg.EnvVars)
	env = append(env, forgeSpecEnv(cfg)...)
	return append(env,
		"SINST_NAME="+cfg.Instance.Name,
		"SINST_ID="+cfg.Instance.ID,
		"SINST_DIR="+filepath.Dir(cfg.GameDir),
		"SINST_MC_DIR="+cfg.GameDir,
		"SINST_JAVA="+javaPath,
		"SINST_JAVA_ARGS="+strings.Join(redactArgs(args), " "),
	)
}

// filterOutClassPathEnv готує середовище для дочірніх процесів гри.
func filterOutClassPathEnv(environ []string) []string {
	environ = childenv.Sanitized(environ)
	out := make([]string, 0, len(environ))
	for _, e := range environ {
		if idx := strings.IndexByte(e, '='); idx >= 0 && isUnsafeJavaEnv(e[:idx]) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// skipManagedJVMArg — JVM-аргументи, які лаунчер передає сам.
func skipManagedJVMArg(a string) bool {
	for _, p := range []string{"-Xms", "-Xmx", "-cp", "--classpath", "-Djava.library.path", "-Dminecraft.launcher.brand", "-Dminecraft.launcher.version", "-DlegacyClassPath"} {
		if strings.HasPrefix(a, p) {
			return true
		}
	}
	return false
}

func skipManagedGameArg(a string) bool {
	for _, p := range []string{"--username", "--version", "--gameDir", "--assetsDir", "--assetIndex", "--uuid", "--accessToken", "--clientId", "--xuid", "--userType", "--versionType", "--width", "--height", "--fullscreen", "--quickPlay"} {
		if strings.HasPrefix(a, p) {
			return true
		}
	}
	return false
}

// versionChain повертає весь ланцюг version.json (loader + батьківські версії), з захистом від циклів.
func versionChain(vjson *VersionJSON, baseDir string) []*VersionJSON {
	var chain []*VersionJSON
	seen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(baseDir) {
		if seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		chain = append(chain, cur)
	}
	return chain
}

// chainUsesBootstrap визначає, чи ланцюг лоадера належить «новому» типу запуску FML (Java 17+).
func chainUsesBootstrap(chain []*VersionJSON) bool {
	for _, v := range chain {
		for _, raw := range v.Arguments.JVM {
			if s, ok := raw.(string); ok && (s == "-p" || s == "--add-modules") {
				return true
			}
		}
	}
	return false
}

func (l *Launcher) IsRunning() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.running
}

// PID повертає ідентифікатор процесу гри (0, якщо гра не запущена або процес ще не стартував).
func (l *Launcher) PID() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.process != nil {
		return l.process.Pid
	}
	return 0
}

// AdoptProcess приймає вже запущений процес гри.
func (l *Launcher) AdoptProcess(pid int, gameDir string, isAlive func(pid int) bool) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	l.mu.Lock()
	l.process = proc
	l.running = true
	l.startAt = time.Now()
	l.adopted = true
	l.mu.Unlock()

	if gameDir == "" || isAlive == nil {
		return true
	}

	tailStop := make(chan struct{})
	tailDone := make(chan struct{})
	go func() {
		defer crashguard.Recover("AdoptProcess")
		defer close(tailDone)
		_ = TailFile(ConsoleLogPath(gameDir), 0, tailStop, func(line string) {
			l.mu.Lock()
			h := l.onOutput
			l.mu.Unlock()
			if h != nil {
				h(line)
			}
		})
	}()

	go func() {
		defer crashguard.Recover("AdoptProcess")
		for isAlive(pid) {
			time.Sleep(1 * time.Second)
		}
		close(tailStop)
		select {
		case <-tailDone:
		case <-time.After(3 * time.Second):
		}
		l.mu.Lock()
		l.running = false
		l.process = nil
		exit := l.onExit
		l.mu.Unlock()
		if exit != nil {
			exit(0)
		}
	}()
	return true
}
