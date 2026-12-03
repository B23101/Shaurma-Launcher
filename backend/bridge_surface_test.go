package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

// Кожен експортований метод App можна викликати з інтерфейсу через міст.
// Методи, яких фронтенд не викликає, мають бути неекспортованими.
func TestBridgeSurfaceMatchesFrontend(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "frontend", "src", "lib", "wails.ts"))
	if err != nil {
		t.Skip("frontend sources not available")
	}
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`call\('([A-Za-z0-9_]+)'`).FindAllStringSubmatch(string(src), -1) {
		used[m[1]] = true
	}
	typ := reflect.TypeOf(&App{})
	for i := 0; i < typ.NumMethod(); i++ {
		if name := typ.Method(i).Name; !used[name] {
			t.Errorf("App.%s is reachable from the UI but wails.ts does not use it; unexport it or add a wrapper", name)
		}
	}
}

// Кожен запис bridgePathArgs має вказувати на рядковий аргумент наявного методу.
func TestBridgePathArgsMatchMethods(t *testing.T) {
	typ := reflect.TypeOf(&App{})
	for name, idx := range bridgePathArgs {
		m, ok := typ.MethodByName(name)
		if !ok {
			t.Errorf("bridgePathArgs: методу %s немає", name)
			continue
		}
		for _, i := range idx {
			if i+1 >= m.Type.NumIn() || m.Type.In(i+1).Kind() != reflect.String {
				t.Errorf("bridgePathArgs: %s аргумент %d не рядок", name, i)
			}
		}
	}
}

func TestBridgePathGuardRejectsNetworkPaths(t *testing.T) {
	arg := func(s string) []json.RawMessage { b, _ := json.Marshal(s); return []json.RawMessage{b} }
	if err := bridgePathGuard("OpenFolder", arg(`\\evil\share`)); err == nil {
		t.Fatal("network path accepted")
	}
	if err := bridgePathGuard("OpenFolder", arg(`C:\Games`)); err != nil {
		t.Fatal(err)
	}
	if err := bridgePathGuard("GetSettings", nil); err != nil {
		t.Fatal(err)
	}
}
