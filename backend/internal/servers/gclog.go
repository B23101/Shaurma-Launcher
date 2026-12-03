// gclog.go — справжня пам'ять JVM для сторінки сервера.
package servers

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// gcLogRelPath — шлях GC-логу відносно теки сервера.
const gcLogRelPath = ".shaurma/gc.log"

// GCLogPath повертає абсолютний шлях GC-логу сервера.
func GCLogPath(serverDir string) string {
	return filepath.Join(serverDir, filepath.FromSlash(gcLogRelPath))
}

// hasOwnGCLogging — чи користувач сам налаштував GC-логування у JVM-аргументах.
func hasOwnGCLogging(args []string) bool {
	for _, a := range args {
		l := strings.ToLower(a)
		switch {
		case strings.HasPrefix(l, "-xlog"), strings.HasPrefix(l, "-xloggc"),
			strings.HasPrefix(l, "-verbose:gc"),
			strings.HasPrefix(l, "-xx:+printgc"), strings.HasPrefix(l, "-xx:+printgcdetails"):
			return true
		}
	}
	return false
}

// GCLogArgs повертає JVM-прапорці, які змушують JVM писати свій GC-звіт у файл (<тека сервера>/.shaurma/gc.log).
func GCLogArgs(javaMajor int, userArgs []string) []string {
	if hasOwnGCLogging(userArgs) {
		return nil
	}
	if javaMajor > 0 && javaMajor <= 8 {
		return []string{
			"-Xloggc:" + gcLogRelPath,
			"-XX:+PrintGCDetails",
			"-XX:+PrintGCTimeStamps",
		}
	}
	return []string{
		"-Xlog:gc:file=" + gcLogRelPath + ":uptime,level,tags",
	}
}

// heapPairRe — формат «used->usedAfter(committed)» з одиницями.
var heapPairRe = regexp.MustCompile(`(\d+(?:\.\d+)?)([BKMG])->(\d+(?:\.\d+)?)([BKMG])\((\d+(?:\.\d+)?)([BKMG])\)`)

// heapPairPercentRe — формат ZGC.
var heapPairPercentRe = regexp.MustCompile(`(\d+(?:\.\d+)?)([BKMG])\(\d+(?:\.\d+)?%\)->(\d+(?:\.\d+)?)([BKMG])\(\d+(?:\.\d+)?%\)`)

// pauseMsRe / pauseSecRe — тривалість паузи.
var (
	pauseMsRe  = regexp.MustCompile(`(\d+(?:\.\d+)?)ms\b`)
	pauseSecRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:secs?|s)\b`)
	gcIDRe     = regexp.MustCompile(`GC\((\d+)\)`)
)

// stripDecorators прибирає провідні декоратори unified logging.
func stripDecorators(line string) string {
	s := strings.TrimSpace(line)
	for strings.HasPrefix(s, "[") {
		i := strings.IndexByte(s, ']')
		if i < 0 {
			break
		}
		s = s[i+1:]
	}
	return s
}

// pauseFrom повертає тривалість паузи, яка стоїть після розібраної групи купи.
func pauseFrom(body string, from int) float64 {
	if from < 0 {
		from = 0
	}
	if m := pauseMsRe.FindAllStringSubmatchIndex(body, -1); len(m) > 0 {
		for _, g := range m {
			if g[0] >= from {
				return parseFloat(body[g[2]:g[3]])
			}
		}
	}
	if m := pauseSecRe.FindAllStringSubmatchIndex(body, -1); len(m) > 0 {
		for _, g := range m {
			if g[0] >= from {
				return parseFloat(body[g[2]:g[3]]) * 1000
			}
		}
	}
	return 0
}

func unitToMB(v float64, unit string) float64 {
	switch unit {
	case "B":
		return v / (1024 * 1024)
	case "K":
		return v / 1024
	case "G":
		return v * 1024
	default:
		return v
	}
}

// GCSample — результат розбору одного GC-рядка.
type GCSample struct {
	UsedMB      float64
	CommittedMB float64
	PauseMs     float64
	Count       int
	At          time.Time
}

// parseGCLine розбирає один рядок GC-логу.
func parseGCLine(line string) (GCSample, bool) {
	var s GCSample
	body := stripDecorators(line)

	pairEnd := -1
	if m := heapPairRe.FindAllStringSubmatchIndex(body, -1); len(m) > 0 {
		last := m[len(m)-1]
		s.UsedMB = unitToMB(parseFloat(body[last[6]:last[7]]), body[last[8]:last[9]])
		s.CommittedMB = unitToMB(parseFloat(body[last[10]:last[11]]), body[last[12]:last[13]])
		pairEnd = last[1]
	} else if m := heapPairPercentRe.FindStringSubmatchIndex(body); m != nil {
		s.UsedMB = unitToMB(parseFloat(body[m[6]:m[7]]), body[m[8]:m[9]])
		pairEnd = m[1]
	} else {
		return s, false
	}

	s.PauseMs = pauseFrom(body, pairEnd)
	if m := gcIDRe.FindStringSubmatch(body); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			s.Count = n + 1
		}
	}
	s.At = time.Now()
	return s, true
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// GCLogReader — інкрементальний читач GC-логу.
type GCLogReader struct {
	path string

	offset int64
	carry  []byte

	sample     GCSample
	valid      bool
	pauseTotal float64
	count      int
}

// NewGCLogReader створює читач для GC-логу сервера.
func NewGCLogReader(serverDir string) *GCLogReader {
	return &GCLogReader{path: GCLogPath(serverDir)}
}

// Reset скидає стан (новий запуск сервера = новий GC-лог).
func (r *GCLogReader) Reset() {
	r.offset = 0
	r.carry = nil
	r.valid = false
	r.pauseTotal = 0
	r.count = 0
	r.sample = GCSample{}
}

// Snapshot повертає накопичені показники (не читаючи файл).
func (r *GCLogReader) Snapshot() (GCSample, int, float64, bool) {
	return r.sample, r.count, r.pauseTotal, r.valid
}

// Poll дочитує файл з останньої позиції й оновлює показники.
func (r *GCLogReader) Poll() {
	st, err := os.Stat(r.path)
	if err != nil {
		return
	}
	size := st.Size()
	if size < r.offset {
		r.Reset()
	}
	if size == r.offset {
		return
	}

	f, err := os.Open(r.path)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(r.offset, 0); err != nil {
		return
	}
	const maxChunk = 1 << 20
	buf := make([]byte, maxChunk)
	n, _ := f.Read(buf)
	if n <= 0 {
		return
	}
	r.offset += int64(n)

	data := append(r.carry, buf[:n]...)
	r.carry = nil
	for {
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		r.consumeLine(string(data[:idx]))
		data = data[idx+1:]
	}
	if len(data) > 0 {
		r.carry = append([]byte(nil), data...)
	}
}

func (r *GCLogReader) consumeLine(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	s, ok := parseGCLine(line)
	if !ok {
		return
	}
	if s.Count > 0 {
		if s.Count > r.count {
			r.count = s.Count
		}
	} else {
		r.count++
	}
	if s.PauseMs > 0 {
		r.pauseTotal += s.PauseMs
	}
	r.sample = s
	r.valid = true
}
