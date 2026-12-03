//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellLinkRoundTrip(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	lnk := filepath.Join(t.TempDir(), "test.lnk")
	if err := createShellLink(lnk, exe, "--launch build1", filepath.Dir(exe), exe+",0", "test"); err != nil {
		t.Fatal(err)
	}
	target, args, err := readShellLink(lnk)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(target, exe) || args != "--launch build1" {
		t.Fatalf("got %q %q", target, args)
	}
}
