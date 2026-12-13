package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestResolveJavaExeFromPATH(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "jdk", "bin")
	want := filepath.Join(bin, "java")
	if runtime.GOOS == "windows" {
		touch(t, filepath.Join(bin, "java.exe"))
		want = filepath.Join(bin, "javaw.exe")
	}
	touch(t, want)
	t.Setenv("PATH", bin)
	if got := (&Manager{}).ResolveJavaExe("java"); got != want {
		t.Fatalf("java з PATH: отримали %s, очікували %s", got, want)
	}
}

func TestResolveJavaExeFor(t *testing.T) {
	root := t.TempDir()
	jdk := filepath.Join(root, "jdk")
	touch(t, filepath.Join(jdk, "bin", "java"))
	touch(t, filepath.Join(jdk, "bin", "java.exe"))
	touch(t, filepath.Join(jdk, "bin", "javaw.exe"))
	macJDK := filepath.Join(root, "temurin.jdk")
	touch(t, filepath.Join(macJDK, "Contents", "Home", "bin", "java"))
	onlyJava := filepath.Join(root, "nojavaw", "bin", "java.exe")
	touch(t, onlyJava)

	cases := []struct {
		goos, in, want string
	}{
		{"linux", jdk, filepath.Join(jdk, "bin", "java")},
		{"linux", filepath.Join(jdk, "bin", "java"), filepath.Join(jdk, "bin", "java")},
		{"darwin", macJDK, filepath.Join(macJDK, "Contents", "Home", "bin", "java")},
		{"darwin", jdk, filepath.Join(jdk, "bin", "java")},
		{"windows", jdk, filepath.Join(jdk, "bin", "javaw.exe")},
		{"windows", filepath.Join(jdk, "bin", "javaw.exe"), filepath.Join(jdk, "bin", "javaw.exe")},
		{"windows", filepath.Join(jdk, "bin", "java.exe"), filepath.Join(jdk, "bin", "javaw.exe")},
		{"windows", onlyJava, onlyJava},
	}
	for _, c := range cases {
		if got := resolveJavaExeFor(c.goos, c.in); got != c.want {
			t.Errorf("%s %s: отримали %s, очікували %s", c.goos, c.in, got, c.want)
		}
	}
}
