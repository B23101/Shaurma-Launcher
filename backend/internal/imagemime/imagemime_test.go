package imagemime

import "testing"

func TestSniffAndExt(t *testing.T) {
	if Sniff([]byte("\x89PNG\r\n\x1a\nxxxx")) != "image/png" || Sniff([]byte("GIF89a..")) != "image/gif" || Sniff([]byte("text")) != "" {
		t.Fatal("sniff")
	}
	if ByExt("a.JPG", "") != "image/jpeg" || ByExt("a.txt", "x") != "x" {
		t.Fatal("ext")
	}
	if got := DataURL([]byte("abc"), "a.webp"); got != "data:image/webp;base64,YWJj" {
		t.Fatal(got)
	}
}

func TestParseDataURL(t *testing.T) {
	if m, b, ok := ParseDataURL("data:image/png;base64,iVBORw0KGgo="); !ok || m != "image/png" || len(b) == 0 {
		t.Fatalf("валідний PNG data URL відхилено: %v %q %d", ok, m, len(b))
	}
	for _, bad := range []string{
		"",
		"data:text/html;base64,PGI+",
		"data:image/svg+xml;base64,PHN2Zz4=",
		"data:image/png,rawnotbase64",
		"data:image/png;base64,!!!",
		"data:image/png;base64,",
	} {
		if _, _, ok := ParseDataURL(bad); ok {
			t.Fatalf("небезпечний/битий data URL прийнято: %q", bad)
		}
	}
}
