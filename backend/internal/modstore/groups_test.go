package modstore

import (
	"os"
	"reflect"
	"testing"
)

func TestGroupsRoundTripAndCleaning(t *testing.T) {
	dir := t.TempDir()
	got, err := WriteGroups(dir, []Group{
		{ID: "a", Name: "  Оптимізація ", Color: "red", Mods: []string{"Sodium", "sodium", "lithium"}},
		{ID: "b", Name: "Карта", Color: "#10b981", Mods: []string{"sodium", "xaero"}},
		{ID: "", Name: "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []Group{{ID: "a", Name: "Оптимізація", Mods: []string{"sodium", "lithium"}}, {ID: "b", Name: "Карта", Color: "#10b981", Mods: []string{"xaero"}}}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(ReadGroups(dir), want) {
		t.Fatalf("%+v", got)
	}
	if _, err := WriteGroups(dir, []Group{{ID: "a", Name: "Карта"}, {ID: "b", Name: "карта"}}); err == nil {
		t.Fatal("однакові назви мали бути відхилені")
	}
	if _, err := WriteGroups(dir, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(GroupsPath(dir)); !os.IsNotExist(err) {
		t.Fatal("порожній файл мав зникнути")
	}
}
