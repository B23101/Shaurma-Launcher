package mods

import "testing"

// TestModsTomlHeaderWithComment — заголовок mods.toml читається разом із коментарем у рядку.
func TestModsTomlHeaderWithComment(t *testing.T) {
	jar := writeJar(t, map[string]string{
		"META-INF/mods.toml": "modLoader=\"javafml\" #mandatory\r\n" +
			"[[mods]] #mandatory\r\n" +
			"modId=\"cupboard\" #mandatory\r\n" +
			"version=\"2.7\"\r\n" +
			"[[dependencies.cupboard]] #optional\r\n" +
			"    modId=\"architectury\" #mandatory\r\n" +
			"    mandatory=true #mandatory\r\n",
	})
	id := NewManager().ModIdentityOf(jar)
	if id.ID != "cupboard" {
		t.Fatalf("modId = %q, очікувалось cupboard", id.ID)
	}
	meta := parseJar(jar)
	if meta == nil || len(meta.Depends) != 1 || meta.Depends[0] != "architectury" {
		t.Fatalf("залежності не розпізнано: %+v", meta)
	}
}
