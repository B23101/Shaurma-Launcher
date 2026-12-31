package main

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/mcoptions"
	"shaurma-launcher-backend/internal/pathlink"
)

func TestTwinNick(t *testing.T) {
	for _, c := range []struct {
		pattern string
		num     int
		want    string
	}{
		{"Test{num}", 3, "Test3"}, {"{num}_bot", 10, "10_bot"}, {"Dev", 2, "Dev2"},
		{"Тест{num}", 1, ""}, {"a{num}", 1, ""}, {"VeryLongNickName{num}", 1, ""}, {"Bad name{num}", 1, ""},
	} {
		got, err := twinNick(c.pattern, c.num)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%q/%d: %q, %v", c.pattern, c.num, got, err)
		}
	}
}

func TestCheckTwinServer(t *testing.T) {
	for addr, ok := range map[string]bool{"localhost:25565": true, "10.0.0.5": true, "play.example.com": true, "[::1]:25565": true,
		"": false, "--demo": false, "a b": false, "http://x": false} {
		if err := checkTwinServer(addr); (err == nil) != ok {
			t.Errorf("%q: %v", addr, err)
		}
	}
}

func TestTwinStatusFromLine(t *testing.T) {
	for _, c := range []struct{ cur, line, want string }{
		{twinLoading, "[Render thread/INFO]: Connecting to localhost, 25565", twinConnecting},
		{twinConnecting, "[Render thread/INFO]: Loaded 12 advancements", twinOnline},
		{twinConnecting, "[Render thread/INFO]: [System] [CHAT] Test1 joined the game", twinOnline},
		{twinLoading, "[Worker/INFO]: Loaded 12 advancements", ""},
		{twinOnline, "[CHAT] <Test2> Connecting to you", ""},
		{twinOnline, "[Render thread/WARN]: Client disconnected with reason: Server closed", twinKicked},
		{twinConnecting, "[Server Connector #1/ERROR]: Couldn't connect to server", twinKicked},
		{twinStopping, "Connecting to localhost, 25565", ""},
	} {
		if got, _ := twinStatusFromLine(c.cur, c.line); got != c.want {
			t.Errorf("%s + %q: %q, want %q", c.cur, c.line, got, c.want)
		}
	}
}

func TestTwinPackArgs(t *testing.T) {
	got := twinPackArgs([]string{"-XX:+UseG1GC", "-Xmx8G", "-Dfoo=1"})
	if len(got) != 1 || got[0] != "-Dfoo=1" {
		t.Fatalf("%v", got)
	}
}

// Профіль твінка бере моди збірки за посиланням і не змінює її файлів, навіть коли його видаляють.
func TestPrepareTwinDirKeepsPackIntact(t *testing.T) {
	root := t.TempDir()
	pack, dir := filepath.Join(root, "pack"), filepath.Join(root, "twins", "1")
	write := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mod, conf, opts := filepath.Join(pack, "mods", "a.jar"), filepath.Join(pack, "config", "x", "a.toml"), filepath.Join(pack, "options.txt")
	write(mod, "jar")
	write(conf, "v=1")
	write(opts, "maxFps:260\nkey_key.jump:key.keyboard.space\n")
	for i := 0; i < 2; i++ {
		if err := prepareTwinDir(pack, dir, false); err != nil {
			t.Fatal(err)
		}
	}
	if !pathlink.IsLink(filepath.Join(dir, "mods")) {
		t.Error("mods має бути посиланням")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "mods", "a.jar")); string(b) != "jar" {
		t.Error("мод недоступний через посилання")
	}
	write(filepath.Join(dir, "config", "x", "a.toml"), "v=twin")
	if b, _ := os.ReadFile(conf); string(b) != "v=1" {
		t.Error("твінок змінив config збірки")
	}
	m, err := mcoptions.ParseFile(filepath.Join(dir, "options.txt"))
	if err != nil || m["maxFps"] != "10" || m["pauseOnLostFocus"] != "false" || m["key_key.jump"] != "key.keyboard.space" {
		t.Errorf("options: %v %v", m, err)
	}
	if b, _ := os.ReadFile(opts); string(b) != "maxFps:260\nkey_key.jump:key.keyboard.space\n" {
		t.Error("options.txt збірки змінено")
	}
	if err := os.RemoveAll(filepath.Join(root, "twins")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mod); err != nil {
		t.Fatal("видалення профілю твінка зачепило моди збірки")
	}
}

func TestProcessStamp(t *testing.T) {
	if s := processStamp(os.Getpid()); s == 0 || s != processStamp(os.Getpid()) {
		t.Fatal("час створення власного процесу має бути сталим")
	}
	if processStamp(0) != 0 {
		t.Fatal("процесу 0 немає")
	}
}
