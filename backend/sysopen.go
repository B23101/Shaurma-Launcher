package main

import (
	"os/exec"

	"shaurma-launcher-backend/internal/childenv"
)

// xdgOpen відкриває шлях або URL системним обробником (Linux/BSD).
func xdgOpen(target string) error {
	if target == "" {
		return nil
	}
	cmd := exec.Command("xdg-open", target)
	cmd.Env = childenv.Clean()
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
