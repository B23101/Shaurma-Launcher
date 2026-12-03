package main

import (
	"reflect"
	"testing"
)

func TestSecondInstanceArgsDropsExePath(t *testing.T) {
	if got := secondInstanceArgs([]string{`C:\Games\Shaurma\ShaurmLauncher.exe`, "--launch", "pack1"}); !reflect.DeepEqual(got, []string{"--launch", "pack1"}) {
		t.Fatalf("got %v", got)
	}
	if got := secondInstanceArgs([]string{"--launch", "pack1"}); !reflect.DeepEqual(got, []string{"--launch", "pack1"}) {
		t.Fatalf("got %v", got)
	}
}

func TestLaunchDuringQuitIsQueued(t *testing.T) {
	quitting.Store(false)
	if queueRelaunchDuringQuit([]string{"app.exe"}) {
		t.Fatal("queued while running normally")
	}
	quitting.Store(true)
	defer quitting.Store(false)
	if !queueRelaunchDuringQuit([]string{"app.exe", "--launch", "x"}) {
		t.Fatal("launch during quit not queued")
	}
	relaunchMu.Lock()
	defer relaunchMu.Unlock()
	if !relaunchWant || !reflect.DeepEqual(relaunchArgsQ, []string{"--launch", "x"}) {
		t.Fatalf("queued %v %v", relaunchWant, relaunchArgsQ)
	}
	relaunchWant = false
}
