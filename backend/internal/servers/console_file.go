// console_file.go — вивід Minecraft-сервера у файл, а не в анонімний pipe.
package servers

import (
	"os"
	"path/filepath"
)

// ServerConsoleLogName — ім'я файлу з виводом сервера в logs/ його теки.
const ServerConsoleLogName = "shaurma-console.log"

// serverConsoleLogPath — шлях до файлу виводу сервера за текою сервера.
func serverConsoleLogPath(dir string) string {
	return filepath.Join(dir, "logs", ServerConsoleLogName)
}

// openServerConsoleLog створює (перезаписуючи) файл виводу сервера і повертає його для cmd.Stdout/cmd.Stderr.
func openServerConsoleLog(dir string) (*os.File, error) {
	p := serverConsoleLogPath(dir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o644)
}
