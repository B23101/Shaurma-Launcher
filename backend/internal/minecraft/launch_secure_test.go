package minecraft

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilterOutClassPathEnvDropsUnsafeJavaVars(t *testing.T) {
	in := []string{
		"PATH=/bin",
		"JAVA_TOOL_OPTIONS=-javaagent:evil.jar",
		"_java_options=-Xmx1M",
		"JDK_JAVA_OPTIONS=-Dx=1",
		"classpath=/tmp",
		"HOME=/home/u",
	}
	got := strings.Join(filterOutClassPathEnv(in), "|")
	for _, bad := range []string{"JAVA_TOOL_OPTIONS", "_java_options", "JDK_JAVA_OPTIONS", "classpath"} {
		if strings.Contains(got, bad+"=") {
			t.Fatalf("%s не прибрано: %s", bad, got)
		}
	}
	if !strings.Contains(got, "PATH=/bin") || !strings.Contains(got, "HOME=/home/u") {
		t.Fatalf("звичайні змінні зникли: %s", got)
	}
}

func TestRedactArgsHidesToken(t *testing.T) {
	args := []string{"--username", "Steve", "--accessToken", "secret", "--uuid", "u", "Steve", "token:secret:u", "--session", "secret"}
	got := redactArgs(args)
	if strings.Contains(strings.Join(got, " "), "secret") {
		t.Fatalf("токен лишився: %v", got)
	}
	if args[3] != "secret" {
		t.Fatal("redactArgs змінив оригінальний зріз")
	}
}

func TestJavaMajorFromRelease(t *testing.T) {
	for content, want := range map[string]int{
		`JAVA_VERSION="17.0.9"`:    17,
		`JAVA_VERSION="1.8.0_392"`: 8,
		`JAVA_VERSION="21"`:        21,
	} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, "bin"), 0o755)
		os.WriteFile(filepath.Join(root, "release"), []byte("IMPLEMENTOR=\"x\"\n"+content+"\n"), 0o644)
		if got := javaMajorFromRelease(filepath.Join(root, "bin", "java")); got != want {
			t.Fatalf("%s: отримали %d, очікували %d", content, got, want)
		}
	}
	if javaMajorFromRelease("java") != 0 {
		t.Fatal("для неабсолютного шляху має бути 0")
	}
}

func TestPrepareJavaCommandArgsFallsBackForJava8(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	os.WriteFile(filepath.Join(root, "release"), []byte(`JAVA_VERSION="1.8.0_392"`+"\n"), 0o644)
	args := []string{"-cp", "a.jar", "Main", "--accessToken", "t"}
	got, cleanup := prepareJavaCommandArgs(filepath.Join(root, "bin", "java"), args, "")
	defer cleanup()
	if len(got) != len(args) {
		t.Fatalf("для Java 8 аргументи мають лишитись у командному рядку: %v", got)
	}
}

// TestArgFileRoundTripWithRealJava перевіряє кодування @file на справжній Java 9+, якщо вона є.
func TestArgFileRoundTripWithRealJava(t *testing.T) {
	javaPath, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java не знайдено")
	}
	if props, err := exec.Command(javaPath, "-XshowSettings:properties", "-version").CombinedOutput(); err == nil {
		for _, line := range strings.Split(string(props), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), " = "); ok && k == "java.home" {
				javaPath = filepath.Join(strings.TrimSpace(v), "bin", filepath.Base(javaPath))
			}
		}
	}
	if javaMajorFromRelease(javaPath) < 9 {
		t.Skip("потрібна Java 9+ з файлом release")
	}
	tricky := `C:\Program Files\a b\"q" 'x' #y`
	args := []string{"-Dshaurma.test=" + tricky, "-XshowSettings:properties", "-version"}
	cmdArgs, cleanup := prepareJavaCommandArgs(javaPath, args, "")
	defer cleanup()
	if len(cmdArgs) != 1 || !strings.HasPrefix(cmdArgs[0], "@") {
		t.Fatalf("очікували @file, отримали %v", cmdArgs)
	}
	out, err := exec.Command(javaPath, cmdArgs...).CombinedOutput()
	if err != nil {
		t.Fatalf("java: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "shaurma.test = "+tricky) {
		t.Fatalf("значення спотворене:\n%s", out)
	}
}

// cp1251Encode імітує Windows ANSI-кодування для кирилиці, щоб перевірити @file без Windows.
func cp1251Encode(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		case r >= 0x410 && r <= 0x44F:
			out = append(out, byte(r-0x410+0xC0))
		case r == 0x456:
			out = append(out, 0xB3) // і
		case r == 0x454:
			out = append(out, 0xBA) // є
		case r == 0x457:
			out = append(out, 0xBF) // ї
		case r == 0x406:
			out = append(out, 0xB2) // І
		case r == 0x404:
			out = append(out, 0xAA) // Є
		case r == 0x407:
			out = append(out, 0xAF) // Ї
		default:
			return nil, false
		}
	}
	return out, true
}

func javaWithRelease(t *testing.T) string {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	os.WriteFile(filepath.Join(root, "release"), []byte(`JAVA_VERSION="25.0.1"`+"\n"), 0o644)
	return filepath.Join(root, "bin", "java")
}

func TestArgFileUsesNativeEncodingForCyrillic(t *testing.T) {
	old := argFileEncode
	argFileEncode = cp1251Encode
	defer func() { argFileEncode = old }()

	args := []string{"--gameDir", `C:\Users\User\.shaurm\installations\немає інвентаря\.minecraft`, "--username", "Їжак_є"}
	got, cleanup := prepareJavaCommandArgs(javaWithRelease(t), args, "")
	defer cleanup()
	if len(got) != 1 || !strings.HasPrefix(got[0], "@") {
		t.Fatalf("очікували @file, отримали %v", got)
	}
	data, err := os.ReadFile(strings.TrimPrefix(got[0], "@"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := cp1251Encode(`"C:\\Users\\User\\.shaurm\\installations\\немає інвентаря\\.minecraft"`)
	if !strings.Contains(string(data), string(want)) {
		t.Fatalf("шлях має бути в cp1251, а не UTF-8: %q", data)
	}
	if strings.Contains(string(data), "немає") {
		t.Fatalf("у @file лишився UTF-8: %q", data)
	}
}

func TestArgFileFallsBackWhenNotRepresentable(t *testing.T) {
	old := argFileEncode
	argFileEncode = cp1251Encode
	defer func() { argFileEncode = old }()

	args := []string{"--username", "Steve🙂", "--accessToken", "t"}
	got, cleanup := prepareJavaCommandArgs(javaWithRelease(t), args, "")
	defer cleanup()
	if len(got) != len(args) || got[1] != "Steve🙂" {
		t.Fatalf("без втрат у @file не вміщається — аргументи мають іти напряму: %v", got)
	}
}
