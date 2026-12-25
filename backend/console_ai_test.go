package main

import (
	"testing"

	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/model"
)

func mkConsoleLine(level, text string) model.ConsoleLine {
	return model.ConsoleLine{Level: level, Text: text}
}

// findCrashReportFile: основний маркер і fallback, порожньо коли немає.
func TestFindCrashReportFile(t *testing.T) {
	lines := []model.ConsoleLine{
		mkConsoleLine(console.LevelInfo, "[10:00:00] [main/INFO] hello"),
		mkConsoleLine(console.LevelError, "#@!@# Game crashed! Crash report saved to: #@!@# C:\\mc\\crash-reports\\crash-1.txt"),
	}
	if got := findCrashReportFile(lines); got != "C:\\mc\\crash-reports\\crash-1.txt" {
		t.Fatalf("основний маркер не знайдено: %q", got)
	}

	fallback := []model.ConsoleLine{
		mkConsoleLine(console.LevelWarn, "[10:00:01] [main/WARN] Crash report saved to: /tmp/crash-2.txt"),
	}
	if got := findCrashReportFile(fallback); got != "/tmp/crash-2.txt" {
		t.Fatalf("fallback-маркер не знайдено: %q", got)
	}

	if got := findCrashReportFile(nil); got != "" {
		t.Fatalf("порожній список мав дати \"\": %q", got)
	}
	if got := findCrashReportFile([]model.ConsoleLine{mkConsoleLine(console.LevelInfo, "nothing here")}); got != "" {
		t.Fatalf("без маркера мав бути \"\": %q", got)
	}
}

func TestSanitizeAIKind(t *testing.T) {
	cases := map[string]string{
		"missing_dependency":   model.AIKindMissingDependency,
		"MISSING_DEPENDENCY":   model.AIKindMissingDependency,
		"mod_conflict":         model.AIKindModConflict,
		"SINGLE_MOD_ERROR":     model.AIKindSingleModError,
		"env_corruption":       model.AIKindEnvCorruption,
		"java_version":         model.AIKindJavaVersion,
		"UNKNOWN":              model.AIKindUnknown,
		"":                     model.AIKindUnknown,
		"totally_made_up_kind": model.AIKindUnknown,
		"missing_dependency. ": model.AIKindUnknown,
	}
	for in, want := range cases {
		if got := sanitizeAIKind(in); got != want {
			t.Fatalf("sanitizeAIKind(%q) = %q, хотіли %q", in, got, want)
		}
	}
}
