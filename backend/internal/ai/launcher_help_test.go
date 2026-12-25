package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Довідка для ШІ має називати розділи так само, як їх бачить гравець.
func TestLauncherHelpNamesMatchInterface(t *testing.T) {
	for i, lang := range []string{"uk", "en"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "src", "lib", "langs", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(data, &texts); err != nil {
			t.Fatal(err)
		}
		for key, names := range uiNames {
			if texts[key] != names[i] {
				t.Errorf("%s: %s у довідці «%s», а в інтерфейсі «%s»", lang, key, names[i], texts[key])
			}
		}
		for _, server := range []bool{false, true} {
			if help := launcherHelp(lang, server); strings.ContainsAny(help, "{}") {
				t.Errorf("%s: у довідці лишилась невідома назва: %s", lang, help)
			}
		}
	}
}

func TestCrashWindowKeepsFirstCause(t *testing.T) {
	lines := []string{
		"[12:00:00] [main/INFO]: Loading",
		"[12:00:01] [main/ERROR]: Failed to init",
		"java.lang.RuntimeException: boom",
		"\tat a.B.c(B.java:1)",
		"Caused by: java.lang.NoSuchMethodError: foo.Bar.baz()V",
		"\tat foo.mod.Main.init(Main.java:7)",
	}
	for i := 0; i < 500; i++ {
		lines = append(lines, "[12:00:02] [main/INFO]: noise")
	}
	w := CrashWindow("", lines)
	for _, want := range []string{"RuntimeException: boom", "Caused by: java.lang.NoSuchMethodError", "foo.mod.Main.init"} {
		if !strings.Contains(w, want) {
			t.Errorf("у вікні журналу немає %q", want)
		}
	}
	if strings.Count(w, "noise") > crashTailLines {
		t.Error("у вікно потрапив зайвий шум")
	}
}

func TestCrashWindowReportFitsLimit(t *testing.T) {
	w := CrashWindow("Description: x\n"+strings.Repeat("a", 90000)+"\n-- System Details --\n"+strings.Repeat("b", 90000), nil)
	if len(w) > crashWindowChars+200 || !strings.Contains(w, "-- System Details --") {
		t.Errorf("вікно репорту має %d символів", len(w))
	}
}

func TestParseCrashResultTolerant(t *testing.T) {
	r, err := parseCrashResult("Ось:\n```json\n{\"cause\":\"x\",\"steps\":[\"a\"]}\n```\nкінець")
	if err != nil || r.Cause != "x" || len(r.Steps) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := parseCrashResult(`{"kind":"UNKNOWN"}`); err == nil {
		t.Error("відповідь без причини має бути помилкою")
	}
}

func TestPromptGivesFindingsAsFacts(t *testing.T) {
	p := buildSystemPrompt("uk", CrashContext{Server: true, Findings: []string{"Порт уже зайнятий"}})
	if !strings.Contains(p, "1. Порт уже зайнятий") || !strings.Contains(p, "сервер Minecraft") {
		t.Error("висновки лаунчера мають потрапити в промт")
	}
}
