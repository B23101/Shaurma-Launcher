package main

import (
	"reflect"
	"testing"

	"shaurma-launcher-backend/internal/model"
)

func TestCleanFoldersDropsInvalidAndRepeated(t *testing.T) {
	in := []model.PackFolder{
		{ID: "a", Name: "  Перша ", PackIds: []string{"p1", "", "p2", "p1"}},
		{ID: "", Name: "Без ID", PackIds: []string{"p3"}},
		{ID: "b", Name: "   ", PackIds: []string{"p4"}},
		{ID: "a", Name: "Дубль", PackIds: []string{"p5"}},
		{ID: "c", Name: "Друга", PackIds: []string{"p2", "p6"}},
	}
	want := []model.PackFolder{
		{ID: "a", Name: "Перша", PackIds: []string{"p1", "p2"}},
		{ID: "c", Name: "Друга", PackIds: []string{"p6"}},
	}
	if got := cleanFolders(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := cleanFolders([]model.ServerFolder(nil)); got == nil || len(got) != 0 {
		t.Fatalf("nil input must give empty non-nil slice, got %#v", got)
	}
}
