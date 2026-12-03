//go:build !windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"strings"
)

// clipboardTool — знайдена в системі утиліта для буфера обміну.
type clipboardTool struct {
	name      string
	textArgs  []string
	imageArgs []string
}

// clipboardCandidates — у порядку пріоритету: Wayland → X11.
func clipboardCandidates() []clipboardTool {
	return []clipboardTool{
		{
			name:      "wl-copy",
			textArgs:  []string{"--type", "text/plain"},
			imageArgs: []string{"--type", "image/png"},
		},
		{
			name:      "xclip",
			textArgs:  []string{"-selection", "clipboard", "-in"},
			imageArgs: []string{"-selection", "clipboard", "-t", "image/png", "-in"},
		},
		{
			name:     "xsel",
			textArgs: []string{"--clipboard", "--input"},
		},
	}
}

// findClipboardTool повертає першу доступну утиліту.
func findClipboardTool(needImage bool) (clipboardTool, error) {
	for _, c := range clipboardCandidates() {
		if needImage && c.imageArgs == nil {
			continue
		}
		if p, err := exec.LookPath(c.name); err == nil {
			c.name = p
			return c, nil
		}
	}
	if needImage {
		return clipboardTool{}, errors.New(
			"копіювання зображення недоступне: постав пакет wl-clipboard (Wayland) або xclip (X11)")
	}
	return clipboardTool{}, errors.New(
		"копіювання недоступне: постав пакет wl-clipboard (Wayland) або xclip/xsel (X11)")
}

// runClipboardTool прогоняє утиліту, подаючи їй вміст через stdin.
func runClipboardTool(tool clipboardTool, args []string, in *bytes.Reader) error {
	cmd := exec.Command(tool.name, args...)
	cmd.Stdin = in
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return fmt.Errorf("не вдалось записати в буфер обміну (%s): %w", tool.name, err)
		}
		return fmt.Errorf("не вдалось записати в буфер обміну (%s): %w — %s", tool.name, err, msg)
	}
	return nil
}

// setClipboardText кладе текст у системний буфер обміну (Ctrl+V у будь-якій програмі сесії).
func setClipboardText(text string) error {
	tool, err := findClipboardTool(false)
	if err != nil {
		return err
	}
	return runClipboardTool(tool, tool.textArgs, bytes.NewReader([]byte(text)))
}

// setClipboardImage кладе зображення у буфер обміну як PNG (image/png).
func setClipboardImage(img image.Image) error {
	if img == nil {
		return errors.New("порожнє зображення")
	}
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return errors.New("порожнє зображення")
	}
	tool, err := findClipboardTool(true)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return fmt.Errorf("не вдалось закодувати зображення у PNG: %w", err)
	}
	return runClipboardTool(tool, tool.imageArgs, bytes.NewReader(buf.Bytes()))
}

// CopyToClipboard — метод, доступний фронтенду (call 'CopyToClipboard').
func (a *App) CopyToClipboard(text string) error {
	return setClipboardText(text)
}

type clipboardReader struct {
	name string
	args []string
}

func clipboardReaderCandidates() []clipboardReader {
	return []clipboardReader{
		{name: "wl-paste", args: []string{"--no-newline"}},
		{name: "xclip", args: []string{"-selection", "clipboard", "-out"}},
		{name: "xsel", args: []string{"--clipboard", "--output"}},
	}
}

// getClipboardText повертає текст із буфера обміну.
func getClipboardText() (string, error) {
	for _, c := range clipboardReaderCandidates() {
		p, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		out, err := exec.Command(p, c.args...).Output()
		if err != nil {
			return "", nil
		}
		return string(out), nil
	}
	return "", errors.New(
		"читання буфера обміну недоступне: постав пакет wl-clipboard (Wayland) або xclip/xsel (X11)")
}

// clipboardText — метод для фронтенду (той самий контракт, що на Windows).
func (a *App) clipboardText() string {
	if safeModeActive() {
		return ""
	}
	s, err := getClipboardText()
	if err != nil {
		return ""
	}
	return s
}
