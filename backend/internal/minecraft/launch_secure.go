package minecraft

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// unsafeJavaEnv — системні змінні, що додають JVM зайві опції; для гри вони прибираються.
// Змінні з налаштувань збірки додаються після цього, тож задані гравцем діють.
var unsafeJavaEnv = []string{
	"JAVA_TOOL_OPTIONS",
	"_JAVA_OPTIONS",
	"JDK_JAVA_OPTIONS",
	"JAVA_OPTIONS",
	"JAVA_ARGS",
	"JAVA_HOME",
	"JRE_HOME",
	"CLASSPATH",
	"CONFIGPATH",
}

func isUnsafeJavaEnv(name string) bool {
	for _, n := range unsafeJavaEnv {
		if strings.EqualFold(name, n) {
			return true
		}
	}
	return false
}

// secretGameArgs — ігрові аргументи, значення яких не можна показувати в логах і змінних середовища.
var secretGameArgs = []string{"--accessToken", "--session"}

// redactArgs повертає копію args, де значення секретних аргументів замінені на ***.
func redactArgs(args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, a := range out {
		if strings.HasPrefix(a, "token:") {
			out[i] = "***" // ${auth_session} старих версій містить токен
		}
	}
	for i := 0; i+1 < len(out); i++ {
		for _, s := range secretGameArgs {
			if out[i] == s {
				out[i+1] = "***"
				i++
				break
			}
		}
	}
	return out
}

var releaseVersionRe = regexp.MustCompile(`^JAVA_VERSION="(\d+)(?:\.(\d+))?`)

// javaMajorFromRelease читає major-версію з файлу release у корені JDK/JRE, без запуску java.
func javaMajorFromRelease(javaPath string) int {
	if javaPath == "" || !filepath.IsAbs(javaPath) {
		return 0
	}
	f, err := os.Open(filepath.Join(filepath.Dir(filepath.Dir(javaPath)), "release"))
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := releaseVersionRe.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		major, _ := strconv.Atoi(m[1])
		if major == 1 && m[2] != "" {
			major, _ = strconv.Atoi(m[2])
		}
		return major
	}
	return 0
}

// quoteArgFileToken кодує аргумент для argument-файлу java (@file): у лапках, з екрануванням.
func quoteArgFileToken(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\f':
			b.WriteString(`\f`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// argFileUsable — чи можна передати args через @file: потрібна Java 9+ і жодного порожнього аргументу.
func argFileUsable(javaMajor int, args []string) bool {
	if javaMajor < 9 {
		return false
	}
	for _, a := range args {
		if a == "" {
			return false
		}
	}
	return true
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// argFileEncode — кодування рядка для @file; підміняється в тестах.
var argFileEncode = argFileNativeBytes

// prepareJavaCommandArgs ховає аргументи запуску (разом із токеном) у тимчасовий @file, доступний лише
// поточному користувачу, щоб їх не було видно в командному рядку процесу. Для Java 8 або невідомої
// версії повертає args без змін. cleanup видаляє файл; викликати після старту процесу.
//
// java читає @file у системному кодуванні (на Windows — ANSI, напр. cp1251), тому кожен рядок кодується
// через argFileEncode. Якщо щось не вміщається в це кодування (емодзі в шляху чи нікові), @file не
// використовується: аргументи йдуть напряму в командний рядок і Windows передає їх без перекодування в UTF-8.
func prepareJavaCommandArgs(javaPath string, args []string, dir string) (cmdArgs []string, cleanup func() error) {
	noop := func() error { return nil }
	if !argFileUsable(javaMajorFromRelease(javaPath), args) {
		return args, noop
	}
	lines := make([][]byte, 0, len(args))
	for _, a := range args {
		b, ok := argFileEncode(quoteArgFileToken(a))
		if !ok {
			return args, noop
		}
		lines = append(lines, b)
	}
	sweepStaleArgFiles()
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, "shaurma-launch-*.args")
	if err != nil {
		return args, noop
	}
	path := f.Name()
	w := bufio.NewWriter(f)
	for _, b := range lines {
		w.Write(b)
		w.WriteByte('\n')
	}
	if err := w.Flush(); err != nil {
		f.Close()
		os.Remove(path)
		return args, noop
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return args, noop
	}
	return []string{"@" + path}, func() error { return os.Remove(path) }
}

// argFileTTL — скільки чекати перед видаленням @file: java читає його одразу при старті, решта — запас на повільний диск.
const argFileTTL = 10 * time.Second

// cleanupArgFileLater видаляє @file через argFileTTL, повторюючи спробу, якщо файл ще зайнятий.
func cleanupArgFileLater(cleanup func() error) {
	go func() {
		time.Sleep(argFileTTL)
		for i := 0; i < 10; i++ {
			if err := cleanup(); err == nil || os.IsNotExist(err) {
				return
			}
			time.Sleep(5 * time.Second)
		}
	}()
}

// sweepStaleArgFiles прибирає @file, що лишились після аварійного закриття лаунчера.
func sweepStaleArgFiles() {
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "shaurma-launch-*.args"))
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && time.Since(fi.ModTime()) > time.Minute {
			os.Remove(m)
		}
	}
}
