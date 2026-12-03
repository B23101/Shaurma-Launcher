// Package verrange — діапазони версій Minecraft для серверів за замовчуванням.
//
// Вираз — частини через кому або пробіл:
//
//	""  або "*"        — усі версії
//	"1.21.1+"          — 1.21.1 і новіші (нові версії гри підхоплюються самі)
//	"1.20-1.20.6"      — від і до включно
//	"<1.19", "<=1.19", ">1.20", ">=1.20"
//	"1.21.x" / "1.21"  — уся гілка 1.21 (1.21, 1.21.1, …)
//	"1.20.1"           — рівно ця версія (якщо в ній три числа)
//	"!1.21.4", "!1.16-1.16.5" — виключити
//
// Версія підходить, якщо збігається хоча б з одним включенням (або включень немає) і з жодним виключенням.
// Снапшоти й інші нечислові версії підходять лише для порожнього виразу / "*".
package verrange

import (
	"fmt"
	"strconv"
	"strings"
)

type part struct {
	exclude bool
	match   func(v []int) bool
}

// Range — розібраний вираз.
type Range struct {
	all   bool
	parts []part
}

// Parse розбирає вираз; помилка — з текстом для користувача.
func Parse(expr string) (Range, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "*" {
		return Range{all: true}, nil
	}
	var r Range
	for _, tok := range strings.FieldsFunc(expr, func(c rune) bool { return c == ',' || c == ';' || c == ' ' }) {
		p, err := parsePart(tok)
		if err != nil {
			return Range{}, err
		}
		r.parts = append(r.parts, p)
	}
	return r, nil
}

func parsePart(tok string) (part, error) {
	p := part{}
	if strings.HasPrefix(tok, "!") {
		p.exclude = true
		tok = strings.TrimSpace(tok[1:])
	}
	bad := func() (part, error) {
		return part{}, fmt.Errorf("незрозуміла частина %q (приклади: 1.21.1+, 1.20-1.20.6, <1.19, 1.21.x, !1.21.4)", tok)
	}
	switch {
	case tok == "" || tok == "*":
		if tok == "" {
			return bad()
		}
		p.match = func([]int) bool { return true }
	case strings.HasSuffix(tok, "+"):
		lo, ok := num(strings.TrimSuffix(tok, "+"))
		if !ok {
			return bad()
		}
		p.match = func(v []int) bool { return cmp(v, lo) >= 0 }
	case strings.HasPrefix(tok, ">="), strings.HasPrefix(tok, "<="):
		b, ok := num(tok[2:])
		if !ok {
			return bad()
		}
		if tok[0] == '>' {
			p.match = func(v []int) bool { return cmp(v, b) >= 0 }
		} else {
			p.match = func(v []int) bool { return cmp(v, b) <= 0 }
		}
	case strings.HasPrefix(tok, ">"), strings.HasPrefix(tok, "<"):
		b, ok := num(tok[1:])
		if !ok {
			return bad()
		}
		if tok[0] == '>' {
			p.match = func(v []int) bool { return cmp(v, b) > 0 }
		} else {
			p.match = func(v []int) bool { return cmp(v, b) < 0 }
		}
	case strings.Contains(tok, "-"):
		a, b, _ := strings.Cut(tok, "-")
		lo, ok1 := num(a)
		hi, ok2 := num(b)
		if !ok1 || !ok2 {
			return bad()
		}
		p.match = func(v []int) bool { return cmp(v, lo) >= 0 && cmp(v, hi) <= 0 }
	default:
		branch := strings.HasSuffix(tok, ".x") || strings.HasSuffix(tok, ".*")
		base := strings.TrimSuffix(strings.TrimSuffix(tok, ".x"), ".*")
		want, ok := num(base)
		if !ok {
			return bad()
		}
		if branch || len(want) <= 2 { // "1.21" = уся гілка
			p.match = func(v []int) bool { return prefix(v, want) }
		} else {
			p.match = func(v []int) bool { return cmp(v, want) == 0 }
		}
	}
	return p, nil
}

// Match — чи підходить версія гри під вираз.
func (r Range) Match(version string) bool {
	if r.all {
		return true
	}
	v, ok := num(version)
	if !ok {
		return false
	}
	included, hasInclude := false, false
	for _, p := range r.parts {
		if p.exclude {
			if p.match(v) {
				return false
			}
			continue
		}
		hasInclude = true
		if p.match(v) {
			included = true
		}
	}
	return included || !hasInclude
}

// Match — скорочення: розібрати й перевірити (некоректний вираз не підходить ні під що).
func Match(expr, version string) bool {
	r, err := Parse(expr)
	return err == nil && r.Match(version)
}

func num(s string) ([]int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	var out []int
	for _, f := range strings.Split(s, ".") {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func cmp(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func prefix(v, p []int) bool {
	for i, n := range p {
		x := 0
		if i < len(v) {
			x = v[i]
		}
		if x != n {
			return false
		}
	}
	return true
}
