package gtranslate

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	got, err := parse([]byte(`[[["Привіт, ","Hello, ",null],["світ","world",null]],null,"en"]`))
	if err != nil || got != "Привіт, світ" {
		t.Fatalf("parse = %q, %v", got, err)
	}
}

func TestSplitKeepsText(t *testing.T) {
	para := strings.Repeat("слово ", 300) + "\n\n"
	text := strings.Repeat(para, 6)
	chunks := split(text)
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}
	if strings.Join(chunks, "") != text {
		t.Fatal("split lost or reordered text")
	}
	for _, c := range chunks {
		if len(c) > maxChunk {
			t.Fatalf("chunk of %d bytes exceeds %d", len(c), maxChunk)
		}
	}
}

// Live check against Google; run with GTRANSLATE_LIVE=1.
func TestMarkdownLive(t *testing.T) {
	if os.Getenv("GTRANSLATE_LIVE") == "" {
		t.Skip("set GTRANSLATE_LIVE=1 to call Google Translate")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	doc := "# Features\n\nThis mod **improves performance** a lot. See [the wiki](https://example.com/wiki) for details.\n\n" +
		"![banner](https://cdn.example.com/b.png)\n\n```java\nint x = 1; // keep me\n```\n\n<p align=\"center\">Works with <code>Sodium</code></p>\n\n- Fast chunks\n- Less lag"
	out, err := Markdown(ctx, doc, "uk")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out)
	for _, keep := range []string{"](https://example.com/wiki)", "![banner](https://cdn.example.com/b.png)", "int x = 1; // keep me", `<p align="center">`, "<code>Sodium</code>"} {
		if !strings.Contains(out, keep) {
			t.Errorf("lost %q", keep)
		}
	}
	if strings.Contains(out, "⟦") {
		t.Error("unrestored marker")
	}
}
