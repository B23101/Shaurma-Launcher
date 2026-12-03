package main

import (
	"runtime"
	"testing"
	"unsafe"
)

// goCString імітує семантику C.GoString: читає байти з ptr до першого NUL.
func goCString(ptr unsafe.Pointer) string {
	if ptr == nil {
		return ""
	}
	var out []byte
	for i := 0; ; i++ {
		c := *(*byte)(unsafe.Pointer(uintptr(ptr) + uintptr(i)))
		if c == 0 {
			return string(out)
		}
		out = append(out, c)
	}
}

func TestCstrPtrNulTerminated(t *testing.T) {
	cases := []string{
		"IsFirstRun",
		"__dispatch",
		"ListPinnedServers",
		"GetBrowserProjectVersions",
		"StartMSLogin",
		"AnalyzeUnusedJava",
		"метод-з-кирилицею",
		"x",
		"",
	}
	for _, s := range cases {
		ptr, keep := cstrPtr(s)
		if s == "" {
			if ptr != nil {
				t.Fatalf("cstrPtr(%q): очікувано nil для порожнього рядка", s)
			}
			runtime.KeepAlive(keep)
			continue
		}
		got := goCString(ptr)
		if got != s {
			t.Fatalf("cstrPtr(%q): C.GoString-читач отримав %q (зсув/зайві байти!)", s, got)
		}
		b := unsafe.Slice((*byte)(ptr), len(s)+1)
		if b[len(s)] != 0 {
			t.Fatalf("cstrPtr(%q): байт[%d] не NUL (0x%02x) — рядок не NUL-завершений", s, len(s), b[len(s)])
		}
		runtime.KeepAlive(keep)
	}
}

// TestCstrPtrIsolatedCopies — дві послідовні алокації не мають «протікати» одна в одну.
func TestCstrPtrIsolatedCopies(t *testing.T) {
	a, aKeep := cstrPtr("IsFirstRun")
	b, bKeep := cstrPtr("GetBrowserProjectVersions")
	defer runtime.KeepAlive(aKeep)
	defer runtime.KeepAlive(bKeep)
	if goCString(a) != "IsFirstRun" {
		t.Fatalf("перший рядок пошкоджено: %q", goCString(a))
	}
	if goCString(b) != "GetBrowserProjectVersions" {
		t.Fatalf("другий рядок пошкоджено: %q", goCString(b))
	}
}
