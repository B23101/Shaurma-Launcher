// Пакет versions містить порт алгоритму FlexVer порівняння версій із Prism Launcher.
package versions

import "sort"

// SectionType — тип секції, як Section::Type у Prism.
type SectionType uint8

const (
	SectionNull SectionType = iota
	SectionTextual
	SectionNumeric
	SectionPreRelease
)

type section struct {
	t SectionType
	v string
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// parse розбиває рядок версії на секції — точний порт Version::parse().
func parse(s string) []section {
	var out []section
	i := 0
	len_ := len(s)
	for i < len_ {
		t := SectionTextual
		c := s[i]
		if c == '+' {
			break
		}
		var v string
		if c == '-' || c == ' ' {
			v += string(c)
			i++
			if i < len_ && !isDigit(rune(s[i])) {
				t = SectionPreRelease
			}
		} else if isDigit(rune(c)) {
			t = SectionNumeric
		}
		for ; i < len_; i++ {
			r := s[i]
			if (isDigit(rune(r)) != (t == SectionNumeric)) ||
				(r == ' ' && t == SectionNumeric) ||
				(r == '-' && t != SectionPreRelease) ||
				r == '+' {
				break
			}
			v += string(r)
		}
		if v != "" {
			if t == SectionNumeric {
				v = trimLeadingZeros(v)
			}
			out = append(out, section{t: t, v: v})
		}
	}
	return out
}

// trimLeadingZeros прибирає всі провідні нулі ("007" → "7", "0" → "").
func trimLeadingZeros(s string) string {
	j := 0
	for j < len(s) && s[j] == '0' {
		j++
	}
	return s[j:]
}

var nullSection = section{t: SectionNull}

// compareSections — порт Section::operator<=>.
func compareSections(a, b section) int {
	if a.t == SectionNumeric && b.t == SectionNumeric {
		if len(a.v) != len(b.v) {
			if len(a.v) < len(b.v) {
				return -1
			}
			return 1
		}
		return compareBytes(a.v, b.v)
	}
	if a.t == SectionNull {
		if b.t == SectionPreRelease {
			return 1
		}
		return -1
	}
	if b.t == SectionNull {
		if a.t == SectionPreRelease {
			return -1
		}
		return 1
	}
	return compareBytes(a.v, b.v)
}

// compareBytes порівнює рядки послідовно за кодопойнтами (як QChar.unicode у Prism для ASCII ідентично).
func compareBytes(a, b string) int {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return 0
}

// Compare порівнює дві версії за FlexVer (порт Version::operator<=>).
func Compare(a, b string) int {
	sa := parse(a)
	sb := parse(b)
	n := len(sa)
	if len(sb) > n {
		n = len(sb)
	}
	for i := 0; i < n; i++ {
		var x, y section
		if i < len(sa) {
			x = sa[i]
		} else {
			x = nullSection
		}
		if i < len(sb) {
			y = sb[i]
		} else {
			y = nullSection
		}
		if c := compareSections(x, y); c != 0 {
			return c
		}
	}
	return 0
}

// SortDesc сортує версії за спаданням (найновіша перша) за FlexVer.
func SortDesc(versions []string) {
	sort.SliceStable(versions, func(i, j int) bool {
		return Compare(versions[i], versions[j]) > 0
	})
}
