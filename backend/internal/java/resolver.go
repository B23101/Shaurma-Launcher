package java

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var versionRe = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

// DetectMajor визначає major-версію Java за шляхом до виконуваного файлу.
func DetectMajor(javaExe string) int {
	if javaExe == "" {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, javaExe, "-version")
	hideConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0
	}
	m := versionRe.FindStringSubmatch(string(out))
	if m == nil {
		return 0
	}
	major, err1 := strconv.Atoi(m[1])
	if err1 != nil {
		return 0
	}
	if major == 1 && len(m) > 2 && m[2] != "" {
		if minor, err2 := strconv.Atoi(m[2]); err2 == nil {
			major = minor
		}
	}
	return major
}

// RecommendedMajor визначає рекомендовану major-версію Java для вказаної версії Minecraft.
func RecommendedMajor(mcVersion string) int {
	if mcVersion == "" {
		return 17
	}
	parts := strings.Split(mcVersion, ".")

	if len(parts) < 2 {
		first := parts[0]
		var numStr strings.Builder
		for i := 0; i < len(first); i++ {
			c := first[i]
			if c >= '0' && c <= '9' {
				numStr.WriteByte(c)
			} else if numStr.Len() > 0 {
				break
			}
		}
		if numStr.Len() > 0 {
			if major, err := strconv.Atoi(numStr.String()); err == nil {
				return mapSnapshotMajor(major)
			}
		}
		return 17
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil {
		first := regexp.MustCompile(`[^0-9]`).Split(mcVersion, 2)[0]
		if first != "" {
			if m, err := strconv.Atoi(first); err == nil {
				return mapSnapshotMajor(m)
			}
		}
		return 17
	}

	if major == 1 {
		minor := 0
		if len(parts) > 1 {
			minor = parseLeadingInt(parts[1])
		}
		patch := 0
		if len(parts) > 2 {
			patch = parseLeadingInt(parts[2])
		}
		if minor >= 21 {
			return 21
		}
		if minor == 20 && patch >= 5 {
			return 21
		}
		if minor >= 17 {
			return 17
		}
		return 8
	}

	return mapSnapshotMajor(major)
}

// mapSnapshotMajor мапує мажорну версію snapshot/internal формату на Java.
func mapSnapshotMajor(major int) int {
	if major >= 30 {
		return major
	}
	if major >= 25 {
		return 25
	}
	if major >= 21 {
		return 21
	}
	if major >= 17 {
		return 17
	}
	return 8
}

// parseLeadingInt витягує число з початку рядка («21w» → 21, «5-pre1» → 5).
func parseLeadingInt(s string) int {
	var numStr strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			numStr.WriteByte(c)
		} else if numStr.Len() > 0 {
			break
		}
	}
	if numStr.Len() == 0 {
		return 0
	}
	n, _ := strconv.Atoi(numStr.String())
	return n
}
