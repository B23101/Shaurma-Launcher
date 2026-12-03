// diagnostics.go — діагностика: вільний порт, перевірка RAM, Java.
package servers

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CheckPortResult — результат перевірки порту.
type CheckPortResult struct {
	Free      bool   `json:"free"`
	Holder    string `json:"holder,omitempty"`
	OurServer string `json:"ourServer,omitempty"`
}

// RunningChecker визначає.
type RunningChecker func(serverID string) bool

// isPortActuallyBound перевіряє реальну зайнятість TCP-порту.
func isPortActuallyBound(port int) bool {
	busy, _, netstatOK := activeListener(port)
	if busy {
		return true
	}

	if dialLoopback(port) {
		return true
	}
	if netstatOK {
		return false
	}

	ln, lErr := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if lErr == nil {
		ln.Close()
		return false
	}
	return true
}

// dialLoopback — чи відповідає хтось на 127.0.0.1:port (тобто порт реально слухають).
func dialLoopback(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// activeListener шукає справжній активний слухач порту через утиліти ОС.
func activeListener(port int) (busy bool, holder string, ok bool) {
	if runtime.GOOS == "windows" {
		return activeListenerWindows(port)
	}
	return activeListenerUnix(port)
}

// netstat/ss — процеси ОС.
var (
	portSnapMu    sync.Mutex
	portSnapLines []string
	portSnapAt    time.Time
	portSnapOK    bool
)

func portSnapshot() ([]string, bool) {
	portSnapMu.Lock()
	defer portSnapMu.Unlock()
	if portSnapOK && time.Since(portSnapAt) < time.Second {
		return portSnapLines, true
	}
	var out []byte
	var err error
	if runtime.GOOS == "windows" {
		cmd := exec.Command("netstat", "-ano")
		hideConsoleWindow(cmd)
		out, err = cmd.CombinedOutput()
	} else {
		out, err = exec.Command("ss", "-ltnH").CombinedOutput()
	}
	if err != nil {
		portSnapOK = false
		portSnapLines = nil
		return nil, false
	}
	portSnapLines = strings.Split(string(out), "\n")
	portSnapAt = time.Now()
	portSnapOK = true
	return portSnapLines, true
}

// activeListenerWindows — netstat -ano: рядок із LISTENING і локальним адресом :<port>.
func activeListenerWindows(port int) (bool, string, bool) {
	lines, ok := portSnapshot()
	if !ok {
		return false, "", false
	}
	busy, holder := scanWindowsPortRows(lines, port)
	return busy, holder, true
}

// scanWindowsPortRows розбирає вивід netstat -ano і каже, чи зайнятий локальний порт.
func scanWindowsPortRows(lines []string, port int) (bool, string) {
	suffix := fmt.Sprintf(":%d", port)
	holder := ""
	for _, line := range lines {
		lower := strings.ToLower(strings.TrimSpace(line))
		if !strings.HasPrefix(lower, "tcp") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		local := fields[1]
		if !strings.HasSuffix(local, suffix) {
			continue
		}
		if strings.Contains(lower, "listening") {
			return true, fmt.Sprintf("PID %s", fields[len(fields)-1])
		}
		if strings.Contains(lower, "time_wait") {
			continue
		}
		if holder == "" {
			holder = fmt.Sprintf("вихідне з'єднання (PID %s)", fields[len(fields)-1])
		}
	}
	if holder != "" {
		return true, holder
	}
	return false, ""
}

// firstEphemeralPort — початок динамічного (ефемерного) діапазону Windows.
const firstEphemeralPort = 49152

// inEphemeralPortRange — чи порт лежить у динамічному діапазоні ОС.
func inEphemeralPortRange(port int) bool {
	return runtime.GOOS == "windows" && port >= firstEphemeralPort && port <= 65535
}

// portScanLimit — верхня межа (не включно) для автоматичного підбору порту.
func portScanLimit() int {
	if runtime.GOOS == "windows" {
		return firstEphemeralPort
	}
	return 65536
}

// activeListenerUnix — ss -ltnH (fallback: lsof).
func activeListenerUnix(port int) (bool, string, bool) {
	suffix := fmt.Sprintf(":%d", port)
	if lines, ok := portSnapshot(); ok {
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[0] != "LISTEN" {
				continue
			}
			if !strings.HasSuffix(fields[3], suffix) {
				continue
			}
			return true, firstLineHolder(line), true
		}
		return false, "", true
	}
	if out, err := exec.Command("lsof", "-n", "-P", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN").CombinedOutput(); err == nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			return false, "", true
		}
		return true, firstLineHolder(text), true
	}
	return false, "", false
}

func firstLineHolder(text string) string {
	line := text
	if i := strings.IndexByte(line, '\n'); i > 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	if len(line) > 80 {
		line = line[:80]
	}
	return line
}

// CheckPortFree перевіряє, чи вільний порт для запуску сервера.
func CheckPortFree(port int, ourServers map[string]*Server, excludeServerID string, isRunning RunningChecker) CheckPortResult {
	for _, srv := range ourServers {
		if srv.ID == excludeServerID {
			continue
		}
		if srv.Port != port {
			continue
		}
		if isRunning != nil && !isRunning(srv.ID) {
			continue
		}
		return CheckPortResult{
			Free:      false,
			OurServer: srv.ID,
			Holder:    fmt.Sprintf("наш сервер «%s»", srv.Name),
		}
	}

	if excludeServerID != "" && isRunning != nil && isRunning(excludeServerID) {
		return CheckPortResult{Free: true}
	}

	if isPortActuallyBound(port) {
		holder := detectPortHolder(port)
		return CheckPortResult{Free: false, Holder: holder}
	}
	return CheckPortResult{Free: true}
}

// ScanFreePort шукає вільний порт починаючи з preferred.
func ScanFreePort(preferred int, ourServers map[string]*Server, excludeServerID string, isRunning RunningChecker) int {
	const vanillaPort = 25565
	const firstAutomaticPort = vanillaPort + 1

	limit := portScanLimit()
	if preferred <= 0 || preferred >= limit {
		preferred = firstAutomaticPort
	}
	reserved := reservedServerPorts(ourServers, excludeServerID)
	reserved[vanillaPort] = true
	scan := func(from, to int) int {
		for port := from; port < to; port++ {
			if reserved[port] || !CheckPortFree(port, ourServers, excludeServerID, isRunning).Free {
				continue
			}
			if canBindServerPort(port) {
				return port
			}
		}
		return 0
	}
	if port := scan(preferred, limit); port != 0 {
		return port
	}
	return scan(firstAutomaticPort, preferred)
}

func reservedServerPorts(ourServers map[string]*Server, excludeServerID string) map[int]bool {
	reserved := make(map[int]bool, len(ourServers)+1)
	for _, srv := range ourServers {
		if srv.ID == excludeServerID {
			continue
		}
		reserved[srv.Port] = true
		if srv.Core == CoreVelocity {
			reserved[detectVelocityPort(srv.Dir)] = true
		} else {
			props := parsePropertiesFile(filepath.Join(srv.Dir, "server.properties"))
			if port, err := strconv.Atoi(props["server-port"]); err == nil {
				reserved[port] = true
			}
		}
	}
	return reserved
}

func canBindServerPort(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	listener.Close()
	return true
}

// CheckRAMResult — результат перевірки пам'яті.
type CheckRAMResult struct {
	Ok             bool `json:"ok"`
	Available      int  `json:"available"`
	Total          int  `json:"total"`
	UsedByLauncher int  `json:"usedByLauncher"`
	UsedByServers  int  `json:"usedByServers"`
}

const ramSafetyMarginMB = 512

// CheckRAM перевіряє, чи вистачить RAM для сервера.
func CheckRAM(ramMB int, usedByServers int) CheckRAMResult {
	totalMB, availMB := getSystemRAM()

	if availMB <= 0 {
		return CheckRAMResult{Ok: true, Available: totalMB, Total: totalMB, UsedByServers: usedByServers}
	}

	return CheckRAMResult{
		Ok:            ramMB+ramSafetyMarginMB <= availMB,
		Available:     availMB,
		Total:         totalMB,
		UsedByServers: usedByServers,
	}
}

// RecommendRAMMB рекомендує RAM для сервера за фізичною пам'яттю та ядром.
func RecommendRAMMB(totalPhysMB int, core string) int {
	var base int
	switch {
	case totalPhysMB >= 16384:
		base = 4096
	case totalPhysMB >= 12288:
		base = 3584
	case totalPhysMB >= 8192:
		base = 3072
	case totalPhysMB >= 6144:
		base = 2560
	default:
		base = 2048
	}

	if core == CorePaper || core == CorePurpur {
		base += 512
	}
	if core == CoreVelocity {
		if totalPhysMB >= 16384 {
			return 1024
		}
		return 512
	}

	maxAllowed := totalPhysMB * 75 / 100
	if maxAllowed < 1024 {
		maxAllowed = 1024
	}
	if base > maxAllowed {
		base = maxAllowed
	}

	return base
}

// detectPortHolder намагається визначити, який процес займає порт.
func detectPortHolder(port int) string {
	if runtime.GOOS == "windows" {
		return detectPortHolderWindows(port)
	}
	return fmt.Sprintf("порт %d зайнятий", port)
}

func detectPortHolderWindows(port int) string {
	suffix := fmt.Sprintf(":%d", port)
	if lines, ok := portSnapshot(); ok {
		for _, line := range lines {
			lower := strings.ToLower(line)
			if !strings.Contains(lower, "listening") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) > 4 && strings.HasSuffix(fields[1], suffix) {
				return fmt.Sprintf("PID %s", fields[len(fields)-1])
			}
		}
		return fmt.Sprintf("порт %d зайнятий", port)
	}
	cmd := exec.Command("netstat", "-ano")
	hideConsoleWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("порт %d зайнятий", port)
	}
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		if strings.Contains(line, suffix) && strings.Contains(line, "LISTENING") {
			fields := strings.Fields(line)
			if len(fields) > 4 {
				pid := fields[len(fields)-1]
				return fmt.Sprintf("PID %s", pid)
			}
		}
	}
	return fmt.Sprintf("порт %d зайнятий", port)
}

// критично для швидкості.
type javaPathCacheEntry struct {
	path string
	at   time.Time
}

var (
	javaPathCache    sync.Map
	javaPathCacheTTL = 60 * time.Second
)

// InvalidateJavaPathCache скидає кеш.
func InvalidateJavaPathCache() {
	javaPathCache.Range(func(k, _ any) bool { javaPathCache.Delete(k); return true })
}

// FindJavaPath шукає java за major версією (з кешем, див. вище).
func FindJavaPath(javaMajor int) (string, error) {
	if cached, ok := javaPathCache.Load(javaMajor); ok {
		e := cached.(javaPathCacheEntry)
		if time.Since(e.at) < javaPathCacheTTL {
			if e.path == "" {
				return "", fmt.Errorf("Java %d не знайдена", javaMajor)
			}
			return e.path, nil
		}
		javaPathCache.Delete(javaMajor)
	}
	path, err := findJavaPathUncached(javaMajor)
	if err != nil {
		javaPathCache.Store(javaMajor, javaPathCacheEntry{path: "", at: time.Now()})
		return "", err
	}
	javaPathCache.Store(javaMajor, javaPathCacheEntry{path: path, at: time.Now()})
	return path, nil
}

// findJavaPathUncached — власне пошук (без кешу): саме тут спавняться процеси.
func findJavaPathUncached(javaMajor int) (string, error) {
	for _, c := range getLauncherJavaCandidates(javaMajor) {
		checkCmd := exec.Command(c, "-version")
		hideConsoleWindow(checkCmd)
		if _, err := checkCmd.CombinedOutput(); err == nil {
			return c, nil
		}
	}

	verCmd := exec.Command("java", "-version")
	hideConsoleWindow(verCmd)
	out, err := verCmd.CombinedOutput()
	if err == nil {
		major := parseJavaMajorFromOutput(string(out))
		if major == javaMajor || javaMajor == 0 {
			javaPath, _ := exec.LookPath("java")
			if javaPath != "" {
				return javaPath, nil
			}
		}
	}

	candidates := javaCandidates(javaMajor)
	for _, c := range candidates {
		checkCmd := exec.Command(c, "-version")
		hideConsoleWindow(checkCmd)
		if _, err := checkCmd.CombinedOutput(); err == nil {
			return c, nil
		}
	}

	return "", fmt.Errorf("Java %d не знайдена", javaMajor)
}

func parseJavaMajorFromOutput(output string) int {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, "version \"")
		if idx < 0 {
			continue
		}
		rest := line[idx+9:]
		end := strings.Index(rest, "\"")
		if end < 0 {
			continue
		}
		ver := rest[:end]
		parts := strings.SplitN(ver, ".", 3)
		if len(parts) < 2 {
			continue
		}
		major, _ := strconv.Atoi(parts[0])
		minor, _ := strconv.Atoi(parts[1])
		if major == 1 && minor > 0 {
			return minor
		}
		return major
	}
	return 0
}

func javaCandidates(major int) []string {
	var paths []string
	if runtime.GOOS == "windows" {
		programFiles := []string{
			`C:\Program Files\Eclipse Adoptium`,
			`C:\Program Files\AdoptOpenJDK`,
			`C:\Program Files\Java`,
			`C:\Program Files\Microsoft`,
			`C:\Program Files\Zulu`,
		}
		for _, pf := range programFiles {
			pattern := fmt.Sprintf("*jdk*%d*", major)
			matches, _ := filepath.Glob(filepath.Join(pf, pattern, "bin", "java.exe"))
			paths = append(paths, matches...)
		}
		if jh := strings.TrimSpace(execEnv("JAVA_HOME")); jh != "" {
			paths = append(paths, filepath.Join(jh, "bin", "java.exe"))
		}
	} else {
		paths = append(paths,
			fmt.Sprintf("/usr/lib/jvm/java-%d-open/bin/java", major),
			fmt.Sprintf("/usr/lib/jvm/java-%d/bin/java", major),
		)
	}
	return paths
}

func execEnv(name string) string {
	return strings.TrimSpace(os.Getenv(name))
}

// launcherJavaDir — тека Java лаунчера (встановлюється з app.go).
var launcherJavaDir string

// SetLauncherJavaDir встановлює шлях до теки Java лаунчера.
func SetLauncherJavaDir(dir string) { launcherJavaDir = dir }

// getLauncherJavaCandidates повертає кандидати Java з теки лаунчера.
func getLauncherJavaCandidates(major int) []string {
	if launcherJavaDir == "" {
		return nil
	}
	exe := "java"
	if runtime.GOOS == "windows" {
		exe = "javaw.exe"
	}
	var paths []string
	if major > 0 {
		paths = append(paths, filepath.Join(launcherJavaDir, fmt.Sprintf("java-%d", major), "bin", exe))
	}
	if major == 0 {
		matches, _ := filepath.Glob(filepath.Join(launcherJavaDir, "java-*", "bin", exe))
		paths = append(paths, matches...)
	}
	paths = append(paths, filepath.Join(launcherJavaDir, "bin", exe))
	return paths
}
