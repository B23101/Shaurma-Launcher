package packdir

import (
	"os"
	"path/filepath"
	"testing"
)

// Тека з самим instance.json на місці звичайної збірки не має ховати справжній варіант.
func TestStubDoesNotHideVariant(t *testing.T) {
	base := t.TempDir()
	mk := func(parts ...string) string {
		dir := filepath.Join(append([]string{base}, parts...)...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	mk("main", ".minecraft")
	mk("main", VariantsDir, "lite", ".minecraft")
	variant := VariantDir(base, "main", "lite")
	stub := mk("main--lite")
	if err := os.WriteFile(filepath.Join(stub, "instance.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	mk("a--b") // звичайна збірка, у назві якої є два дефіси

	if got := Dir(base, "main--lite"); got != variant {
		t.Fatalf("тека варіанта: %s", got)
	}
	seen := map[string]string{}
	for _, e := range List(base) {
		if seen[e.ID] != "" {
			t.Fatalf("%s у списку двічі", e.ID)
		}
		seen[e.ID] = e.Dir
	}
	if seen["main--lite"] != variant || seen["a--b"] == "" || seen["main"] == "" {
		t.Fatalf("список: %v", seen)
	}

	// Відокремлений варіант має власну гру на звичайному місці.
	mk("main--lite", ".minecraft")
	if got := Dir(base, "main--lite"); got != stub {
		t.Fatalf("самостійна збірка: %s", got)
	}
}
