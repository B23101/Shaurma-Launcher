package ai

import (
	"regexp"
	"strings"
)

const (
	crashWindowChars  = 24000
	crashErrorChars   = 15000
	crashFramesPerErr = 7
	crashTailLines    = 60
)

var (
	reFrame   = regexp.MustCompile(`^\s*(at\s+\S|\.\.\. \d+ more)`)
	reErrLine = regexp.MustCompile(`(?i)exception|\berror\b|/fatal\]|\bfatal\b|caused by|requires|missing|incompatible|could not|failed to|crash|invalid dist`)
	reLogTime = regexp.MustCompile(`^\[[^\]]{4,40}\]\s*`)
)

// CrashWindow вибирає з журналу те, за чим видно причину: перші винятки разом із їхніми «Caused by» і кінець журналу.
func CrashWindow(report string, lines []string) string {
	if strings.TrimSpace(report) != "" {
		return reportWindow(report)
	}
	tailFrom := max(0, len(lines)-crashTailLines)
	var errs strings.Builder
	seen := map[string]bool{}
	for i := 0; i < tailFrom && errs.Len() < crashErrorChars; i++ {
		line := lines[i]
		if reFrame.MatchString(line) || !reErrLine.MatchString(line) {
			continue
		}
		key := reLogTime.ReplaceAllString(strings.TrimSpace(line), "")
		if seen[key] {
			continue
		}
		seen[key] = true
		errs.WriteString(cutLine(line) + "\n")
		for n := 0; i+1 < tailFrom && reFrame.MatchString(lines[i+1]); n++ {
			i++
			if n < crashFramesPerErr {
				errs.WriteString(cutLine(lines[i]) + "\n")
			}
		}
	}
	var out strings.Builder
	if errs.Len() > 0 {
		out.WriteString("=== Помилки за порядком появи ===\n" + errs.String() + "\n=== Кінець журналу ===\n")
	}
	for _, l := range lines[tailFrom:] {
		out.WriteString(cutLine(l) + "\n")
	}
	return cutText(out.String(), crashWindowChars)
}

// reportWindow лишає з краш-репорту стек і початок відомостей про систему: список модів іде окремо.
func reportWindow(report string) string {
	head, details, ok := strings.Cut(report, "-- System Details --")
	if !ok {
		return cutText(report, crashWindowChars)
	}
	return cutText(head, crashWindowChars-6000) + "\n-- System Details --" + cutText(details, 6000)
}

func cutLine(s string) string {
	return cutText(strings.TrimRight(s, "\r\n"), 600)
}

func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
