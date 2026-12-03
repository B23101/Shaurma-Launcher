package main

import "shaurma-launcher-backend/internal/jvmargs"

// ValidateJvmArgs — для редактора JVM-аргументів: повертає аргументи, які запуск відхилить (з причиною).
func (a *App) ValidateJvmArgs(raw string) []jvmargs.Rejection {
	_, rejected := jvmargs.SanitizeUser(raw)
	if rejected == nil {
		return []jvmargs.Rejection{}
	}
	return rejected
}
