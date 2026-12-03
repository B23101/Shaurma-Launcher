package mods

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var pctRun = regexp.MustCompile(`(?:%[0-9A-Fa-f]{2})+`)

// unsafeNameChars — символи, які Windows не дозволяє в іменах файлів, плюс % (URL-кодування).
var unsafeNameChars = strings.NewReplacer("/", "_", "\\", "_", "%", "_", ":", "_", "<", "_", ">", "_", "\"", "_", "|", "_", "?", "_", "*", "_")

// windowsReserved — імена пристроїв, які Windows не дозволяє як імена файлів (з будь-яким розширенням).
var windowsReserved = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true}

// SafeFileName зводить ім'я файлу з мережі до одного безпечного компонента: розкодовує %XX, замінює роздільники шляху
// й заборонені Windows символи на «_», прибирає крапки й пробіли в кінці та обходить зарезервовані імена (CON, NUL…).
func SafeFileName(name string) string {
	if strings.Contains(name, "%") {
		name = pctRun.ReplaceAllStringFunc(name, func(run string) string {
			b, err := hex.DecodeString(strings.ReplaceAll(run, "%", ""))
			if err != nil || !utf8.Valid(b) {
				return run
			}
			return string(b)
		})
	}
	name = unsafeNameChars.Replace(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, " .")
	if name == "" || name == "." || name == ".." {
		return "_"
	}
	if base, _, _ := strings.Cut(name, "."); windowsReserved[strings.ToUpper(base)] {
		name = "_" + name
	}
	return name
}

// SafeFileNameOr — як SafeFileName, але повертає fallback, якщо від імені нічого не лишилося.
func SafeFileNameOr(name, fallback string) string {
	if s := SafeFileName(strings.TrimSpace(name)); s != "_" {
		return s
	}
	return fallback
}

// FixUnsafeFileNames перейменовує jar-файли (і .jar.disabled) з "%" в імені на безпечні.
func FixUnsafeFileNames(modsDir string) [][2]string {
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil
	}
	var done [][2]string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		old := e.Name()
		if !strings.Contains(old, "%") {
			continue
		}
		if !strings.HasSuffix(old, ".jar") && !strings.HasSuffix(old, disabledSuffix) {
			continue
		}
		fixed := SafeFileName(old)
		if fixed == old {
			continue
		}
		src := filepath.Join(modsDir, old)
		dst := filepath.Join(modsDir, fixed)
		if dstInfo, err := os.Stat(dst); err == nil {
			srcInfo, serr := os.Stat(src)
			if serr == nil && srcInfo.Size() == dstInfo.Size() {
				if os.Remove(src) == nil {
					done = append(done, [2]string{old, fixed})
				}
				continue
			}
			dst = uniqueName(modsDir, fixed)
		}
		if os.Rename(src, dst) == nil {
			done = append(done, [2]string{old, filepath.Base(dst)})
		}
	}
	return done
}

func uniqueName(dir, name string) string {
	ext := ""
	base := name
	if strings.HasSuffix(base, disabledSuffix) {
		ext = disabledSuffix
		base = strings.TrimSuffix(base, disabledSuffix)
	} else if strings.HasSuffix(base, ".jar") {
		ext = ".jar"
		base = strings.TrimSuffix(base, ".jar")
	}
	for i := 1; ; i++ {
		cand := filepath.Join(dir, base+"_"+strconv.Itoa(i)+ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
}
