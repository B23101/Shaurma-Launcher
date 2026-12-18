// process.go — запуск/зупинка/консоль процесу Minecraft-сервера.
package servers

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"
	"sync"
	"time"

	"shaurma-gameprocess"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/model"
)

// processInfo — внутрішня інформація про запущений процес сервера.
type processInfo struct {
	process   *os.Process
	stdin     io.WriteCloser
	startTime time.Time
	status    ServerStatus
	core      string
	dir       string
	recovered bool
	mu        sync.Mutex
	exited    chan struct{}
}

// Manager — менеджер запущених процесів серверів.
type Manager struct {
	mu                sync.RWMutex
	running           map[string]*processInfo
	bufers            map[string]*console.Buffer
	onLine            func(serverID string, line model.ConsoleLine)
	onStatus          func(serverID string, status ServerStatus)
	onInstallProgress func(serverID string, p ServerInstallProgress)
	onPlayer          func(serverID string, ev PlayerEvent)
}

// NewManager створює новий менеджер процесів.
func NewManager() *Manager {
	return &Manager{
		running: make(map[string]*processInfo),
		bufers:  make(map[string]*console.Buffer),
	}
}

// SetCallbacks встановлює обробники подій.
func (m *Manager) SetCallbacks(onLine func(string, model.ConsoleLine), onStatus func(string, ServerStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onLine = onLine
	m.onStatus = onStatus
}

// SetInstallProgressCallback встановлює обробник структурованого прогресу встановлення ядра.
func (m *Manager) SetInstallProgressCallback(fn func(string, ServerInstallProgress)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onInstallProgress = fn
}

// SetPlayerCallback встановлює обробник подій входу/виходу гравців ("server:player").
func (m *Manager) SetPlayerCallback(fn func(string, PlayerEvent)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onPlayer = fn
}

// notifyPlayer розсилає подію входу/виходу.
func (m *Manager) notifyPlayer(serverID string, ev PlayerEvent) {
	m.mu.RLock()
	fn := m.onPlayer
	m.mu.RUnlock()
	if fn != nil {
		fn(serverID, ev)
	}
}

// IsRunning повертає true, якщо сервер запущено.
func (m *Manager) IsRunning(serverID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pi, ok := m.running[serverID]
	if !ok {
		return false
	}
	pi.mu.Lock()
	defer pi.mu.Unlock()
	return pi.status.Status == "running" || pi.status.Status == "starting"
}

// GetStatus повертає статус сервера.
func (m *Manager) GetStatus(serverID string) ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pi, ok := m.running[serverID]
	if !ok {
		return ServerStatus{Status: "stopped"}
	}
	pi.mu.Lock()
	defer pi.mu.Unlock()
	s := pi.status
	if s.Status == "running" {
		s.UptimeSec = int64(time.Since(pi.startTime).Seconds())
	}
	return s
}

// GetBuffer повертає консольний буфер сервера.
func (m *Manager) GetBuffer(serverID string) *console.Buffer {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.bufers[serverID]
}

// Start запускає сервер.
func (m *Manager) Start(srv *Server, javaPath string) error {
	args := buildCommand(srv)
	if len(args) == 0 {
		return fmt.Errorf("неможливо сформувати команду запуску для ядра %s", srv.Core)
	}

	cmd := exec.Command(javaPath, args...)
	cmd.Dir = srv.Dir
	setNewProcessGroup(cmd)
	hideConsoleWindow(cmd)

	input, stdin, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("stdin pipe: %w", err)
	}
	defer input.Close()
	m.mu.Lock()
	if _, exists := m.running[srv.ID]; exists {
		m.mu.Unlock()
		stdin.Close()
		return fmt.Errorf("сервер %s вже запущено", srv.ID)
	}
	_ = os.MkdirAll(filepath.Join(srv.Dir, ".shaurma"), 0755)
	_ = os.Remove(GCLogPath(srv.Dir))
	consoleFile, err := openServerConsoleLog(srv.Dir)
	if err != nil {
		m.mu.Unlock()
		stdin.Close()
		return fmt.Errorf("console log: %w", err)
	}
	pi := &processInfo{
		stdin:     stdin,
		startTime: time.Now(),
		status:    ServerStatus{Status: "starting"},
		core:      srv.Core,
		dir:       srv.Dir,
		exited:    make(chan struct{}),
	}
	pi.mu.Lock()
	m.running[srv.ID] = pi
	buf := m.ensureBufferLocked(srv.ID)
	m.mu.Unlock()

	proc, err := gameprocess.Start(cmd, input, consoleFile)
	consoleFile.Close()
	if err != nil {
		stdin.Close()
		pi.status.Status = "stopped"
		pi.mu.Unlock()
		m.mu.Lock()
		delete(m.running, srv.ID)
		delete(m.bufers, srv.ID)
		m.mu.Unlock()
		close(pi.exited)
		return fmt.Errorf("start server: %w", err)
	}
	pi.process = proc
	pi.status.PID = proc.Pid
	statusSnapshot := pi.status
	pi.mu.Unlock()
	m.notifyStatus(srv.ID, statusSnapshot)

	log.Printf("[servers] запущено %s (PID %d) у %s", srv.Name, proc.Pid, srv.Dir)

	go func(id string, info *processInfo, b *console.Buffer, path string) {
		defer crashguard.Recover("m.followLogFile")
		m.followLogFile(id, info, b, path, 0)
	}(srv.ID, pi, buf, serverConsoleLogPath(srv.Dir))

	writeRuntimeRecord(srv.Dir, runtimeRecord{
		PID:       proc.Pid,
		CreatedNs: snapshotProcess(proc.Pid).CreateNs,
		StartedAt: pi.startTime.UnixMilli(),
		Core:      srv.Core,
		Port:      srv.Port,
		Java:      javaPath,
	})

	StartStatsCollection(srv.ID, pi, srv.Port, srv.Dir, srv.RAMMB)

	{
		_f, _a0, _a1 := m.watchProcess, srv.ID, proc
		go func() {
			defer crashguard.Recover("m.watchProcess")
			_f(_a0, _a1)
		}()
	}

	return nil
}

// Stop зупиняє сервер.
func (m *Manager) Stop(serverID string, graceful bool) error {
	m.mu.RLock()
	pi, ok := m.running[serverID]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("сервер %s не запущено", serverID)
	}

	pi.mu.Lock()
	if pi.status.Status == "stopping" || pi.status.Status == "stopped" {
		pi.mu.Unlock()
		return nil
	}
	pi.status.Status = "stopping"
	statusSnapshot := pi.status
	pi.mu.Unlock()
	m.notifyStatus(serverID, statusSnapshot)

	if graceful {
		stopCmd := "stop\n"
		if srv, err := m.serverCoreOf(serverID); err == nil {
			stopCmd = CoreForStopCommand(srv) + "\n"
		}
		_, err := pi.stdin.Write([]byte(stopCmd))
		if err == nil {
			select {
			case <-pi.exited:
				return nil
			case <-time.After(30 * time.Second):
				log.Printf("[servers] graceful stop timeout для %s, kill", serverID)
			}
		} else {
			log.Printf("[servers] graceful stop: не вдалось написати в stdin %s: %v — kill", serverID, err)
		}
	}

	m.killProcess(serverID)
	select {
	case <-pi.exited:
	case <-time.After(10 * time.Second):
		log.Printf("[servers] %s не завершився навіть після kill за 10с", serverID)
	}
	return nil
}

// serverCoreOf повертає ядро запущеного сервера за його ID.
func (m *Manager) serverCoreOf(serverID string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pi, ok := m.running[serverID]
	if !ok {
		return "", fmt.Errorf("не запущено")
	}
	pi.mu.Lock()
	defer pi.mu.Unlock()
	return pi.core, nil
}

// SendCommand надсилає команду в stdin сервера.
func (m *Manager) SendCommand(serverID, cmd string) error {
	m.mu.RLock()
	pi, ok := m.running[serverID]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("сервер %s не запущено", serverID)
	}
	pi.mu.Lock()
	status := pi.status.Status
	pi.mu.Unlock()
	if status != "running" {
		return fmt.Errorf("сервер %s не запущено", serverID)
	}
	if cmd == "" {
		return nil
	}
	_, err := pi.stdin.Write([]byte(cmd + "\n"))
	return err
}

// killProcess примусово завершує процес і всіх нащадків.
func (m *Manager) killProcess(serverID string) error {
	m.mu.RLock()
	pi, ok := m.running[serverID]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	pi.mu.Lock()
	proc := pi.process
	pi.mu.Unlock()
	if proc == nil {
		return nil
	}

	if runtime.GOOS == "windows" {
		cmd := exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprintf("%d", proc.Pid))
		hideConsoleWindow(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Printf("[servers] taskkill %s: %v (%s)", serverID, err, strings.TrimSpace(string(out)))
			return proc.Kill()
		}
	} else {
		_ = proc.Signal(os.Interrupt)
		pid := proc.Pid
		time.AfterFunc(3*time.Second, func() {
			if !m.IsRunning(serverID) {
				return
			}
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		})
	}
	return nil
}

// markServerReady переводить статус у "running", коли в лозі з'явився рядок "Done …!".
func (m *Manager) markServerReady(serverID string) {
	m.mu.Lock()
	pi, ok := m.running[serverID]
	m.mu.Unlock()
	if !ok {
		return
	}
	pi.mu.Lock()
	if pi.status.Status != "starting" {
		pi.mu.Unlock()
		return
	}
	pi.status.Status = "running"
	s := pi.status
	pi.mu.Unlock()
	m.notifyStatus(serverID, s)
	log.Printf("[servers] %s готовий (running)", serverID)
}

// watchProcess спостерігає за завершенням процесу.
func (m *Manager) watchProcess(serverID string, proc *os.Process) {
	state, waitErr := proc.Wait()

	m.mu.Lock()
	pi, ok := m.running[serverID]
	if !ok {
		m.mu.Unlock()
		return
	}

	exitCode := 0
	if state != nil {
		exitCode = state.ExitCode()
	} else if waitErr != nil {
		exitCode = -1
	}

	pi.mu.Lock()
	prevStatus := pi.status.Status
	if prevStatus == "stopping" {
		pi.status.Status = "stopped"
	} else if exitCode == 0 {
		pi.status.Status = "stopped"
	} else {
		pi.status.Status = "crashed"
		pi.status.LastError = fmt.Sprintf("exit code %d", exitCode)
	}
	pi.status.ExitCode = exitCode
	s := pi.status
	pi.mu.Unlock()

	delete(m.running, serverID)
	pi.stdin.Close()
	m.mu.Unlock()

	removeRuntimeRecord(pi.dir)

	StopStatsCollection(serverID)
	ClearOnlinePlayers(serverID)
	m.notifyPlayer(serverID, PlayerEvent{Action: "reset", At: time.Now().UnixMilli(), Count: 0, List: []string{}})
	m.notifyStatus(serverID, s)
	log.Printf("[servers] %s завершено (exit %d, status: %s)", serverID, exitCode, s.Status)

	close(pi.exited)
}

// EnsureBuffer повертає буфер консолі сервера, створюючи його за потреби.
func (m *Manager) EnsureBuffer(serverID string) *console.Buffer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ensureBufferLocked(serverID)
}

func (m *Manager) ensureBufferLocked(serverID string) *console.Buffer {
	if buf, ok := m.bufers[serverID]; ok {
		return buf
	}
	buf := console.NewBuffer(10000)
	m.bufers[serverID] = buf
	return buf
}

// KeepBufferAfterStop повертає true, якщо буфер консолі має зберігатися після зупинки сервера.
func (m *Manager) KeepBufferAfterStop(serverID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.bufers[serverID]
	return ok
}

// ClearBuffer видаляє буфер консолі сервера (використовується при видаленні сервера).
func (m *Manager) ClearBuffer(serverID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.bufers, serverID)
}

// NotifyInstallLine пише SYSTEM-рядок install-прогресу в буфер консолі і шле його тим самим каналом подій "server:line".
func (m *Manager) NotifyInstallLine(serverID, text string) {
	buf := m.EnsureBuffer(serverID)
	line := buf.AppendLevel(console.LevelSystem, text)
	m.notifyLine(serverID, line)
}

// NotifyInstallProgress шле структурований прогрес встановлення ядра через окремий канал "server:install-progress".
func (m *Manager) NotifyInstallProgress(serverID string, p ServerInstallProgress) {
	m.mu.RLock()
	fn := m.onInstallProgress
	m.mu.RUnlock()
	if fn != nil {
		fn(serverID, p)
	}
}

// NotifyInstallStatus шле проміжний статус (наприклад "installing") в підписку "server:status".
func (m *Manager) NotifyInstallStatus(serverID, status string) {
	m.notifyStatus(serverID, ServerStatus{Status: status})
}

func (m *Manager) notifyLine(serverID string, line model.ConsoleLine) {
	m.mu.RLock()
	fn := m.onLine
	m.mu.RUnlock()
	if fn != nil {
		fn(serverID, line)
	}
}

// GetServerConsoleSnapshot повертає знімок буфера консолі сервера.
func (m *Manager) GetServerConsoleSnapshot(serverID string) []model.ConsoleLine {
	return m.EnsureBuffer(serverID).Snapshot()
}

func (m *Manager) notifyStatus(serverID string, status ServerStatus) {
	m.mu.RLock()
	fn := m.onStatus
	m.mu.RUnlock()
	if fn != nil {
		fn(serverID, status)
	}
	if status.Status == "running" || status.Status == "stopped" || status.Status == "crashed" || status.Status == "error" {
		m.NotifyInstallLine(serverID, fmt.Sprintf("[SYSTEM] Сервер: %s (PID: %d)", status.Status, status.PID))
	}
}

// StopAll зупиняє всі запущені сервери (graceful).
func (m *Manager) StopAll() {
	m.mu.RLock()
	ids := make([]string, 0, len(m.running))
	for id := range m.running {
		ids = append(ids, id)
	}
	m.mu.RUnlock()
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_ = m.Stop(id, true)
		}(id)
	}
	wg.Wait()
}

// RunningIDs — ідентифікатори серверів, що зараз запущені (для вікна зупинки при виході).
func (m *Manager) RunningIDs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.running))
	for id := range m.running {
		ids = append(ids, id)
	}
	return ids
}

// utf8JVMArgs змушує Java читати stdin і писати stdout/stderr у UTF-8. Без них на Windows консоль
// сервера пише в системному кодуванні (cp1251/cp866), і кирилиця в лозі стає «».
var utf8JVMArgs = []string{
	"-Dfile.encoding=UTF-8",
	"-Dstdin.encoding=UTF-8",
	"-Dsun.stdin.encoding=UTF-8",
	"-Dstdout.encoding=UTF-8",
	"-Dsun.stdout.encoding=UTF-8",
	"-Dstderr.encoding=UTF-8",
	"-Dsun.stderr.encoding=UTF-8",
}

// Розділ 2.1.
func buildCommand(srv *Server) []string {
	jvmArgs := parseArgs(srv.JvmArgs)
	if srv.JvmArgs == "" {
		if srv.Core == CoreVelocity {
			jvmArgs = parseArgs(DefaultProxyJVMArgs(srv.RAMMB))
		} else {
			jvmArgs = parseArgs(DefaultJVMArgs(srv.JavaMajor, srv.RAMMB))
		}
	}
	// Свої прапорці користувача йдуть після UTF-8, тож він може їх перевизначити.
	jvmArgs = append(append([]string{}, utf8JVMArgs...), jvmArgs...)

	jvmArgs = append(jvmArgs, GCLogArgs(srv.JavaMajor, jvmArgs)...)

	var jarArgs []string

	switch srv.Core {
	case CoreVelocity:
		jarArgs = []string{"-jar", filepath.Join(srv.Dir, "velocity.jar")}

	case CoreForge:
		jarArgs = buildModdedLoaderArgs(srv, "net/minecraftforge/forge")

	case CoreNeoForge:
		jarArgs = buildModdedLoaderArgs(srv, "net/neoforged/neoforge")

	case CoreFabric:
		jarArgs = buildLoaderJarArgs(srv, "fabric-server-launch.jar")

	case CoreQuilt:
		jarArgs = buildLoaderJarArgs(srv, "quilt-server-launch.jar")

	case CorePaper, CorePurpur, CoreVanilla:
		jar := "server.jar"
		if srv.Core == CorePaper || srv.Core == CorePurpur {
			jar = findServerJar(srv.Dir)
		}
		jarArgs = []string{"-jar", filepath.Join(srv.Dir, jar), "--nogui"}

	default:
		jarArgs = []string{"-jar", filepath.Join(srv.Dir, "server.jar"), "--nogui"}
	}

	if srv.ProgramArgs != "" {
		jarArgs = append(jarArgs, parseArgs(srv.ProgramArgs)...)
	}

	return append(jvmArgs, jarArgs...)
}

// buildLoaderJarArgs — Fabric/Quilt.
func buildLoaderJarArgs(srv *Server, jarName string) []string {
	return []string{"-jar", filepath.Join(srv.Dir, jarName), "nogui"}
}

// buildModdedLoaderArgs — спільний хелпер для Forge й NeoForge (розділ 2.1).
func buildModdedLoaderArgs(srv *Server, vendorPath string) []string {
	cfg, err := resolveLaunchConfig(srv.Dir, srv.Core, srv.LoaderVer)
	if err != nil {
		log.Printf("[servers] resolveLaunchConfig(%s): %v — фолбек на server.jar", srv.ID, err)
		return []string{"-jar", filepath.Join(srv.Dir, "server.jar"), "nogui"}
	}

	if cfg.ArgsFile != "" {
		argsFile := filepath.Join(srv.Dir, filepath.FromSlash(cfg.ArgsFile))
		userArgsFile := filepath.Join(srv.Dir, "user_jvm_args.txt")
		var result []string
		if fileExists(userArgsFile) {
			result = append(result, "@"+userArgsFile)
		}
		result = append(result, "@"+argsFile, "nogui")
		return result
	}

	if cfg.JarPath != "" {
		return []string{"-jar", filepath.Join(srv.Dir, cfg.JarPath), "nogui"}
	}

	if vendorPath == "net/neoforged/neoforge" {
		if argsFile, ok := findLoaderArgsFile(srv.Dir, filepath.Join("net", "neoforged", "neoforge"), srv.LoaderVer); ok {
			log.Printf("[servers] NeoForge fallback: знайдено args-файл %s на диску", argsFile)
			cfg.ArgsFile = argsFile
			if err := saveLaunchConfig(srv.Dir, LaunchConfig{ArgsFile: argsFile}); err == nil {
				log.Printf("[servers] NeoForge: збережено launch_config.json з args-файлом")
			}
			userArgsFile := filepath.Join(srv.Dir, "user_jvm_args.txt")
			var result []string
			if fileExists(userArgsFile) {
				result = append(result, "@"+userArgsFile)
			}
			result = append(result, "@"+argsFile, "nogui")
			return result
		}
	}

	_ = vendorPath
	return []string{"-jar", filepath.Join(srv.Dir, "server.jar"), "nogui"}
}

// findServerJar шукає основний jar-файл у папці сервера.
func findServerJar(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "server.jar"
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "paper-") && strings.HasSuffix(name, ".jar") {
			return name
		}
		if strings.HasPrefix(name, "purpur-") && strings.HasSuffix(name, ".jar") {
			return name
		}
	}
	return "server.jar"
}

// parseArgs розбиває рядок аргументів на слайс (простий спліт по пробілах).
func parseArgs(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return strings.Fields(s)
}
