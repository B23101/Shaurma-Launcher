package autostart

// quotedCommand — значення Run-ключа Windows.
func quotedCommand(exePath string, args []string) string {
	cmd := `"` + exePath + `"`
	for _, a := range args {
		cmd += " " + a
	}
	return cmd
}

// execLine — значення Exec= у XDG .desktop: шлях без лапок + аргументи.
func execLine(exePath string, args []string) string {
	line := exePath
	for _, a := range args {
		line += " " + a
	}
	return line
}
