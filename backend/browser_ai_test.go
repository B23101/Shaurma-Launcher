package main

import (
	"strings"
	"testing"
)

// Тест виконує init() пакета main (включно з усіма regexp.MustCompile).
func TestStripMarkdownHTML(t *testing.T) {
	cases := []struct{ in, want string }{
		{"**bold text**", ""},
		{"__under__", ""},
		{"~~strike~~", ""},
		{"`code`", ""},
		{"*italic*", "italic"},
		{"text *it* end", "text it end"},
		{"[link](https://example.com)", ""},
		{"![img](https://example.com/a.png)", ""},
		{"<b>tag</b> &amp; text", "tag   text"},
		{"# Header", "Header"},
		{"- item one\n- item two", "• item one\n• item two"},
		{"* item", "• item"},
		{"plain text", "plain text"},
		{"a\n\n\n\nb", "a\n\nb"},
	}
	for _, c := range cases {
		got := stripMarkdownHTML(c.in)
		if got != c.want {
			t.Errorf("stripMarkdownHTML(%q) = %q, очікувано %q", c.in, got, c.want)
		}
	}
	long := "## Title\n\n**Bold** and *italic* with [link](https://x.com)\n\n- a\n- b\n\n```code```"
	if out := stripMarkdownHTML(long); !strings.Contains(out, "Title") {
		t.Errorf("довгий опис обрізав заголовок: %q", out)
	}
}
