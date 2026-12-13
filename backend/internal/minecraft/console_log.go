package minecraft

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"
	"time"
	"unicode/utf8"
)

// ConsoleLogName — ім'я файлу з виводом гри в теці logs/ збірки.
const ConsoleLogName = "shaurma-console.log"

// ConsoleLogPath повертає шлях до консольного лог-файлу збірки за її GameDir.
func ConsoleLogPath(gameDir string) string {
	return filepath.Join(gameDir, "logs", ConsoleLogName)
}

// openConsoleLog створює (перезаписуючи) консольний лог-файл.
func openConsoleLog(gameDir string) (*os.File, error) {
	p := ConsoleLogPath(gameDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o644)
}

// tailPollInterval — як часто перевіряємо, чи дописав щось процес у файл.
const tailPollInterval = 100 * time.Millisecond

// tailMaxLine — максимальна довжина одного рядка.
const tailMaxLine = 1024 * 1024

// TailFile читає файл path від початку і викликає onLine для кожного завершеного рядка.
func TailFile(path string, waitForFile time.Duration, stop <-chan struct{}, onLine func(string)) error {
	f, err := openWithWait(path, waitForFile, stop)
	if err != nil {
		return err
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 64*1024)
	var partial strings.Builder

	readAvailable := func() {
		for {
			chunk, err := reader.ReadString('\n')
			if len(chunk) > 0 {
				if strings.HasSuffix(chunk, "\n") {
					partial.WriteString(chunk[:len(chunk)-1])
					emitLine(&partial, onLine)
				} else {
					partial.WriteString(chunk)
					if partial.Len() > tailMaxLine {
						emitLine(&partial, onLine)
					}
				}
			}
			if err != nil {
				return
			}
		}
	}

	ticker := time.NewTicker(tailPollInterval)
	defer ticker.Stop()
	for {
		readAvailable()
		select {
		case <-stop:
			time.Sleep(50 * time.Millisecond)
			readAvailable()
			if partial.Len() > 0 {
				emitLine(&partial, onLine)
			}
			return nil
		case <-ticker.C:
		}
	}
}

// emitLine віддає накопичений рядок, прибираючи хвостовий \r (Windows CRLF), і скидає накопичувач.
func emitLine(sb *strings.Builder, onLine func(string)) {
	line := decodeConsoleLine(strings.TrimSuffix(sb.String(), "\r"))
	sb.Reset()
	if isAuthlibHTTPWarning(line) {
		return
	}
	if onLine != nil {
		onLine(line)
	}
}

// isAuthlibHTTPWarning — попередження authlib-injector про HTTP. Скінова служба працює через локальний
// loopback-проксі, тому воно не стосується безпеки і лише засмічує консоль.
func isAuthlibHTTPWarning(line string) bool {
	return strings.Contains(line, "[authlib-injector] [WARNING] You are using HTTP protocol")
}

// openWithWait відкриває файл на читання, за потреби чекаючи його появи.
func openWithWait(path string, wait time.Duration, stop <-chan struct{}) (*os.File, error) {
	deadline := time.Now().Add(wait)
	for {
		f, err := os.Open(path)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, os.ErrNotExist) || wait <= 0 || time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-stop:
			return nil, err
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// procExit — результат очікування виходу власного дочірнього процесу.
type procExit struct {
	done chan struct{}
	code int
}

func newProcExit(proc *os.Process) *procExit {
	pe := &procExit{done: make(chan struct{})}
	go func() {
		defer crashguard.Recover("newProcExit")
		code := -1
		if state, err := proc.Wait(); err == nil {
			code = state.ExitCode()
		}
		pe.code = code
		close(pe.done)
	}()
	return pe
}

// decodeConsoleLine виправляє рядки не в UTF-8. Частина виводу (напр. authlib-injector) Java пише в системному
// кодуванні Windows (cp1251), і без перекодування шлях «Нова збірка» у консолі лаунчера стає «����� ���������».
// Коректний UTF-8 лишається без змін.
func decodeConsoleLine(line string) string {
	if utf8.ValidString(line) {
		return line
	}
	return decodeNativeConsole(line)
}
