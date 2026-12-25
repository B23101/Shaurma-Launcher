package main

import (
	"fmt"
	"os"

	"shaurma-gameprocess/sandbox"
)

// handleSandboxSetupCommand дає пісочниці разові дозволи, які може змінити лише адміністратор.
// Лаунчер запускає себе з цим прапорцем через запит Windows (UAC); звичайне вікно не відкривається.
func handleSandboxSetupCommand() {
	if len(os.Args) < 2 || os.Args[1] != "--sandbox-setup" {
		return
	}
	if err := sandbox.SetupElevated(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
