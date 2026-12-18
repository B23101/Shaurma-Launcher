package custompack_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/store"
)

// instance.json спільний для опису збірки та налаштувань інстансу: жоден запис не має стирати чуже.
func TestInstanceFileKeepsBothOwners(t *testing.T) {
	instances := t.TempDir()
	st, err := store.Open(t.TempDir(), instances)
	if err != nil {
		t.Fatal(err)
	}
	packs := custompack.NewStore(instances)
	pack, err := custompack.Create(packs, instances, custompack.CreateParams{
		Name: "Test", MCVersion: "1.21.1", Icon: "ti-flame",
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(step, icon string) map[string]any {
		t.Helper()
		got, ok := packs.Get(pack.ID)
		if !ok || got.Icon != icon {
			t.Fatalf("%s: icon = %q, want %q", step, got.Icon, icon)
		}
		raw, err := os.ReadFile(filepath.Join(instances, pack.ID, "instance.json"))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]any{}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	check("create", "ti-flame")

	cfg, _, err := st.GetInstanceConfig(pack.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ID, cfg.JavaProviderOverride = pack.ID, "temurin"
	if err := st.SaveInstanceConfig(cfg); err != nil {
		t.Fatal(err)
	}
	check("save config", "ti-flame")

	if err := st.AddPlaytime(pack.ID, 60); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPlaytimeSession(pack.ID, "acc", "nick", 60, time.Now()); err != nil {
		t.Fatal(err)
	}
	check("play", "ti-flame")

	if _, _, err := packs.Update(pack.ID, func(p *custompack.Pack) error { p.Description = "d"; return nil }); err != nil {
		t.Fatal(err)
	}
	m := check("edit", "ti-flame")
	if m["javaProviderOverride"] != "temurin" || m["playtimeSessions"] == nil || m["playtimeSeconds"] != float64(60) {
		t.Fatalf("edit dropped instance settings: %v", m)
	}

	// Порожнє поле Pack мусить справді очищатися, а не лишатися зі старого файлу.
	if _, _, err := packs.Update(pack.ID, func(p *custompack.Pack) error { p.Icon, p.Description = "", ""; return nil }); err != nil {
		t.Fatal(err)
	}
	m = check("clear", "")
	if _, ok := m["description"]; ok {
		t.Fatalf("description not cleared: %v", m)
	}
}
