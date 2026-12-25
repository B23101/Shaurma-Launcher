// crashai.go — «лікар» Minecraft-сервера: краш-репорт, logs/latest.log і консоль → зрозумілі причини.
package servers

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/autorepair"
)

// crashCache — кеш результатів аналізу (хеш вхідних даних → відповідь).
var (
	crashCacheMu sync.RWMutex
	crashCache   = make(map[string]string)
)

// CrashAnalysis — результат аналізу.
type CrashAnalysis struct {
	HasCrash bool   `json:"hasCrash"`
	FileName string `json:"fileName"`
	Error    string `json:"error"`
	Analysis string `json:"analysis"`
	CacheHit bool   `json:"cacheHit"`
	// Found — локальний аналіз знайшов конкретну причину (не лише «невідома помилка»).
	Found bool `json:"found"`
	// Healthy — сервер запустився, і в журналі немає помилок.
	Healthy bool `json:"healthy"`
	// LogText — вікно журналу для ШІ (не йде в UI).
	LogText string `json:"-"`
	// Report — чи є в журналі свіжий краш-репорт.
	Report bool `json:"-"`
}

const (
	crashFreshFor  = 6 * time.Hour
	latestLogLines = 1200
	maxReportBytes = 200 * 1024
)

// AnalyzeServerCrash — аналіз лише за текою сервера (без консолі та ядра).
func AnalyzeServerCrash(serverDir string) CrashAnalysis {
	return AnalyzeServer(&Server{Dir: serverDir}, nil)
}

// AnalyzeServer збирає свіжий краш-репорт, журнал і консоль та шукає причину збою.
func AnalyzeServer(srv *Server, consoleLines []string) CrashAnalysis {
	report, reportName := freshCrashReport(srv.Dir)
	lines := consoleLines
	source := ""
	if len(lines) < 5 {
		if ll := tailLines(filepath.Join(srv.Dir, "logs", "latest.log"), latestLogLines); len(ll) > 0 {
			lines = ll
			source = "logs/latest.log"
		}
	}
	if report == "" && len(lines) == 0 {
		return CrashAnalysis{Error: "Немає ні краш-репорту, ні журналу: запустіть сервер, щоб з'явився logs/latest.log"}
	}
	name := reportName
	if name == "" {
		name = source
	}
	if name == "" {
		name = "console"
	}

	joined := strings.Join(lines, "\n")
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(srv.Core+"|"+report+"|"+joined)))
	base := CrashAnalysis{HasCrash: true, FileName: name, LogText: ai.CrashWindow(report, lines), Report: report != ""}
	crashCacheMu.RLock()
	cached, ok := crashCache[hash]
	crashCacheMu.RUnlock()
	if ok {
		base.CacheHit = true
		return base.with(cached, !strings.HasPrefix(cached, unknownPrefix) && cached != notStartedText)
	}

	analysis, found := diagnoseServer(srv, report, lines)

	crashCacheMu.Lock()
	if len(crashCache) > 100 {
		crashCache = make(map[string]string)
	}
	crashCache[hash] = analysis
	crashCacheMu.Unlock()

	return base.with(analysis, found)
}

func (c CrashAnalysis) with(analysis string, found bool) CrashAnalysis {
	c.Analysis, c.Found, c.Healthy = analysis, found, analysis == healthyText
	return c
}

const (
	unknownPrefix  = "Не вдалося автоматично"
	healthyText    = "Сервер запустився без критичних помилок."
	startedPrefix  = "Сервер запустився, але є проблеми:"
	notStartedText = "Сервер не дійшов до повного запуску, а помилок у журналі немає: його зупинили або він завис на завантаженні."
	fixPrefix      = "Як виправити: "
	evidencePrefix = "У журналі: "
)

// Finding — одна знайдена причина, розкладена на частини для показу.
type Finding struct {
	Title    string
	Detail   string
	Steps    []string
	Evidence []string
}

// Findings розкладає текст аналізу на окремі причини.
func (c CrashAnalysis) Findings() []Finding {
	if !c.Found || c.Healthy {
		return nil
	}
	var out []Finding
	for _, part := range strings.Split(c.Analysis, "\n\n") {
		title, rest, _ := strings.Cut(strings.TrimSpace(part), "\n")
		if !strings.HasPrefix(title, "• ") {
			continue
		}
		f := Finding{Title: strings.TrimPrefix(title, "• ")}
		var detail []string
		for _, line := range strings.Split(rest, "\n") {
			if s, ok := strings.CutPrefix(line, fixPrefix); ok {
				f.Steps = append(f.Steps, strings.Split(s, "; ")...)
			} else if s, ok := strings.CutPrefix(line, evidencePrefix); ok {
				f.Evidence = strings.Split(s, " | ")
			} else if line != "" {
				detail = append(detail, line)
			}
		}
		f.Detail = strings.Join(detail, "\n")
		out = append(out, f)
	}
	return out
}

// diagnoseServer — спільний рушій діагностики збірок + серверні правила.
func diagnoseServer(srv *Server, report string, lines []string) (string, bool) {
	var parts []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			parts = append(parts, s)
		}
	}

	combined := strings.Join(lines, "\n") + "\n" + report
	// Сервер дійшов до «Done» і не впав після цього: попередження mixin/конфігів — не причина збою.
	started := reDone.MatchString(combined)
	crashed := report != "" || reFatal.MatchString(combined)
	for _, p := range serverPatterns(combined, started && !crashed) {
		add(p)
	}
	if ns := missingNamespaces(combined); len(ns) > 0 {
		add(namespaceAdvice(srv.Dir, ns))
	}
	if !started && !crashed && len(parts) == 0 && len(lines) > 0 {
		return notStartedText, false
	}
	if started && !crashed {
		if len(parts) == 0 {
			return healthyText, true
		}
		return startedPrefix + "\n\n" + strings.Join(parts, "\n\n"), true
	}

	in := autorepair.Input{
		Lines:            lines,
		GameDir:          srv.Dir,
		Loader:           loaderOfCore(srv.Core),
		MinecraftVersion: srv.MCVersion,
		LoaderVersion:    srv.LoaderVer,
		CrashReport:      &report,
	}
	for _, is := range autorepair.Diagnose(in).Issues {
		if is.ID == "unknown_crash" || is.ID == "account" || is.ID == "graphics" || is.ID == "recent_mods" {
			continue
		}
		add(formatIssue(is))
	}

	if len(parts) == 0 {
		if ex := firstException(combined); ex != "" {
			return unknownPrefix + " визначити причину. Перше виключення:\n" + ex, false
		}
		return unknownPrefix + " визначити причину: у журналі немає помилок.", false
	}
	return strings.Join(parts, "\n\n"), true
}

func formatIssue(is autorepair.Issue) string {
	var b strings.Builder
	b.WriteString("• " + is.Title)
	if is.Detail != "" {
		b.WriteString("\n" + is.Detail)
	}
	for _, f := range is.Fixes {
		if len(f.Steps) > 0 {
			b.WriteString("\n" + fixPrefix + strings.Join(f.Steps, "; "))
			break
		}
	}
	if is.Manual != "" {
		b.WriteString("\n" + is.Manual)
	}
	if len(is.Evidence) > 0 {
		ev := is.Evidence
		if len(ev) > 3 {
			ev = ev[:3]
		}
		b.WriteString("\n" + evidencePrefix + strings.Join(ev, " | "))
	}
	return b.String()
}

func loaderOfCore(core string) string {
	switch core {
	case CoreFabric, CoreQuilt, CoreForge, CoreNeoForge:
		return core
	}
	return "vanilla"
}

var (
	reEULA          = regexp.MustCompile(`(?i)You need to agree to the EULA`)
	rePortBusy      = regexp.MustCompile(`(?i)FAILED TO BIND TO PORT|Address already in use|BindException`)
	reOOM           = regexp.MustCompile(`OutOfMemoryError|GC overhead limit exceeded`)
	reClientOnly    = regexp.MustCompile(`(?i)Attempted to load class (net/minecraft/client/[\w/$]+) for invalid dist DEDICATED_SERVER|Cannot load class (net\.minecraft\.client\.[\w.$]+) in environment type SERVER|NoClassDefFoundError: (net/minecraft/client/[\w/$]+)`)
	reClientMod     = regexp.MustCompile(`(?i)Mod File: (?:[^\n]*[/\\])?([^\n/\\]+\.jar)`)
	reMixinMod      = regexp.MustCompile(`(?i)from mod ([\w.\-]+)`)
	rePluginLoad    = regexp.MustCompile(`(?i)Could not load '?plugins[/\\]([^'\s]+\.jar)'?`)
	rePluginDep     = regexp.MustCompile(`(?i)Unknown/missing dependency plugins: \[([^\]]+)\]`)
	rePluginAPI     = regexp.MustCompile(`(?i)Unsupported API version ([\w.\-]+)`)
	reJavaClass     = regexp.MustCompile(`(?i)UnsupportedClassVersionError|class file version (\d+)`)
	reWorldCorrupt  = regexp.MustCompile(`(?i)(?:Exception|Failed)[^\n]{0,80}(?:reading|loading) (?:region|chunk|level\.dat)`)
	reDone          = regexp.MustCompile(`Done \([\d.,]+m?s\)!`)
	reFatal         = regexp.MustCompile(`(?i)Exception in server tick loop|Encountered an unexpected exception|Failed to start the minecraft server|This crash report has been saved|Missing or unsupported mandatory dependencies|Incompatible mods found|ModLoadingException|Mod loading has failed|FormattedException`)
	reMissingNS     = regexp.MustCompile(`(?i)(?:unknown string|Unknown (?:item|block|entity|fluid|enchantment|effect|registry key|element name|recipe serializer|biome|feature)[^']{0,20})\s*'([a-z0-9_.\-]+):[a-z0-9_./\-]+'`)
	reOverloaded    = regexp.MustCompile(`Can't keep up! Is the server overloaded\? Running (\d+)ms`)
	reExceptionLine = regexp.MustCompile(`(?m)^[^\n]*(?:Exception|Error)[^\n]*$`)
)

// serverPatterns — проблеми, характерні саме для сервера. healthy — сервер нормально запустився.
func serverPatterns(text string, healthy bool) []string {
	var out []string
	if m := reOverloaded.FindAllStringSubmatch(text, -1); len(m) >= 3 {
		out = append(out, fmt.Sprintf("• Сервер не встигає (%d разів «Can't keep up»)\nДодайте RAM, зменшіть view-distance або приберіть важкі моди.", len(m)))
	}
	if reEULA.MatchString(text) {
		out = append(out, "• EULA не прийнято\nВідкрийте eula.txt у теці сервера й поставте eula=true.")
	}
	if rePortBusy.MatchString(text) {
		out = append(out, "• Порт уже зайнятий\nЗупиніть інший сервер на цьому порту або змініть server-port у server.properties.")
	}
	if reOOM.MatchString(text) {
		out = append(out, "• Серверу не вистачило пам'яті (OutOfMemoryError)\nЗбільште RAM у налаштуваннях сервера.")
	}
	if m := reClientOnly.FindStringSubmatch(text); m != nil && !healthy {
		cls := firstNonEmpty(m[1:]...)
		mod := ""
		if mm := reClientMod.FindStringSubmatch(text); mm != nil {
			mod = mm[1]
		} else if mm := reMixinMod.FindStringSubmatch(text); mm != nil {
			mod = mm[1]
		}
		msg := "• На сервері стоїть клієнтський мод\nСервер не може завантажити клас гри " + strings.ReplaceAll(cls, "/", ".") + "."
		if mod != "" {
			msg += "\nЙмовірний мод: " + mod + " — видаліть його з mods/ сервера."
		} else {
			msg += "\nПриберіть із mods/ сервера моди лише для клієнта (міні-карти, шейдери, меню, HUD)."
		}
		out = append(out, msg)
	}
	for _, m := range rePluginDep.FindAllStringSubmatch(text, 5) {
		out = append(out, "• Плагіну бракує залежності: "+m[1]+"\nДодайте цей плагін у plugins/.")
	}
	for _, m := range rePluginLoad.FindAllStringSubmatch(text, 5) {
		out = append(out, "• Плагін не завантажився: "+m[1]+"\nПеревірте, що він для цієї версії ядра, або оновіть його.")
	}
	if m := rePluginAPI.FindStringSubmatch(text); m != nil {
		out = append(out, "• Плагін для новішої версії API ("+m[1]+")\nОновіть ядро сервера або візьміть стару версію плагіна.")
	}
	if reJavaClass.MatchString(text) && strings.Contains(text, "UnsupportedClassVersionError") {
		out = append(out, "• Невідповідна версія Java\nОберіть новішу Java у налаштуваннях сервера.")
	}
	if reWorldCorrupt.MatchString(text) {
		out = append(out, "• Пошкоджені файли світу\nВідновіть світ із бекапу.")
	}
	return out
}

// namespaceAdvice — чи мода немає взагалі, чи стоїть інша версія.
func namespaceAdvice(serverDir string, ns []string) string {
	entries, _ := os.ReadDir(filepath.Join(serverDir, "mods"))
	var absent, wrongVer []string
	for _, n := range ns {
		key := strings.ReplaceAll(strings.ToLower(n), "_", "")
		found := ""
		for _, e := range entries {
			fn := strings.ReplaceAll(strings.ToLower(e.Name()), "_", "")
			fn = strings.ReplaceAll(fn, "-", "")
			if strings.HasSuffix(fn, ".jar") && strings.Contains(fn, strings.ReplaceAll(key, "-", "")) {
				found = e.Name()
				break
			}
		}
		if found != "" {
			wrongVer = append(wrongVer, n+" ("+found+")")
		} else {
			absent = append(absent, n)
		}
	}
	var b []string
	if len(absent) > 0 {
		b = append(b, "• Рецепти/нагороди посилаються на моди, яких немає на сервері: "+strings.Join(absent, ", ")+
			"\nВстановіть ці моди на сервер — тієї ж версії, що у збірці.")
	}
	if len(wrongVer) > 0 {
		b = append(b, "• Мод на сервері іншої версії, ніж очікують дані: "+strings.Join(wrongVer, ", ")+
			"\nПоставте на сервер ту саму версію (і для того ж ядра), що у збірці гравців.")
	}
	return strings.Join(b, "\n\n")
}

// missingNamespaces — простори імен модів, на які посилаються дані, але сервер їх не знає.
func missingNamespaces(text string) []string {
	count := map[string]int{}
	var order []string
	for _, line := range strings.Split(text, "\n") {
		// Досягнення сумісності з необов'язковими модами — звичайний шум.
		if strings.Contains(line, "custom advancement") {
			continue
		}
		m := reMissingNS.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ns := strings.ToLower(m[1])
		if ns == "minecraft" || ns == "c" || ns == "forge" || ns == "neoforge" {
			continue
		}
		if count[ns] == 0 {
			order = append(order, ns)
		}
		count[ns]++
	}
	if len(order) > 8 {
		order = order[:8]
	}
	return order
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func firstException(text string) string {
	m := reExceptionLine.FindString(text)
	if len(m) > 400 {
		m = m[:400]
	}
	return strings.TrimSpace(m)
}

// freshCrashReport — найновіший краш-репорт, якщо він свіжий.
func freshCrashReport(serverDir string) (string, string) {
	p := GetLatestCrashFile(serverDir)
	if p == "" {
		return "", ""
	}
	info, err := os.Stat(p)
	if err != nil || time.Since(info.ModTime()) > crashFreshFor {
		return "", ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", ""
	}
	if len(data) > maxReportBytes {
		data = data[:maxReportBytes]
	}
	return string(data), filepath.Base(p)
}

// tailLines — останні n рядків файлу.
func tailLines(path string, n int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var ring []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		ring = append(ring, sc.Text())
		if len(ring) > n*2 {
			ring = append([]string(nil), ring[len(ring)-n:]...)
		}
	}
	if len(ring) > n {
		ring = ring[len(ring)-n:]
	}
	return ring
}

// GetLatestCrashFile повертає шлях до останнього crash-репорту.
func GetLatestCrashFile(serverDir string) string {
	crashDir := filepath.Join(serverDir, "crash-reports")
	entries, err := os.ReadDir(crashDir)
	if err != nil {
		return ""
	}
	type cand struct {
		name string
		at   time.Time
	}
	var list []cand
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "crash-") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, cand{e.Name(), info.ModTime()})
	}
	if len(list) == 0 {
		return ""
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at.After(list[j].at) })
	return filepath.Join(crashDir, list[0].name)
}

// HasCrashReport перевіряє чи є crash-reports у сервері.
func HasCrashReport(serverDir string) bool {
	return GetLatestCrashFile(serverDir) != ""
}
