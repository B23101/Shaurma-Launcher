// Package imagemime визначає MIME-тип зображень і будує data URL.
package imagemime

import (
	"encoding/base64"
	"path/filepath"
	"strings"
)

// Sniff повертає MIME-тип за першими байтами зображення або "", якщо формат невідомий.
func Sniff(data []byte) string {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// ByExt повертає MIME-тип за розширенням файлу або fallback, якщо це не зображення.
func ByExt(name, fallback string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	}
	return fallback
}

// DataURL кодує зображення в data: URL; тип визначає за байтами, а потім за назвою.
func DataURL(data []byte, name string) string {
	ct := Sniff(data)
	if ct == "" {
		ct = ByExt(name, "image/png")
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// ParseDataURL розкодовує base64 data: URL зображення PNG, JPEG, GIF або WebP.
func ParseDataURL(s string) (mime string, body []byte, ok bool) {
	const pfx = "data:"
	if !strings.HasPrefix(s, pfx) {
		return "", nil, false
	}
	comma := strings.IndexByte(s, ',')
	if comma < 0 {
		return "", nil, false
	}
	meta := s[len(pfx):comma]
	if !strings.HasSuffix(meta, ";base64") {
		return "", nil, false
	}
	mime = strings.TrimSuffix(meta, ";base64")
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return "", nil, false
	}
	b, err := base64.StdEncoding.DecodeString(s[comma+1:])
	if err != nil || len(b) == 0 {
		return "", nil, false
	}
	return mime, b, true
}
