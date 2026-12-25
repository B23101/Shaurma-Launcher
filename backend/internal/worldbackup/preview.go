package worldbackup

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"io"
	"strings"
)

// Inspect читає з копії назву світу, дату останньої гри та icon.png, не розпаковуючи архів.
func Inspect(zipPath string) (Preview, error) {
	var p Preview
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return p, err
	}
	defer r.Close()
	main := "" // теки Paper: world, world_nether, world_the_end — назва й іконка беруться з першої
	for _, f := range r.File {
		if top, _, ok := strings.Cut(f.Name, "/"); ok && (main == "" || len(top) < len(main)) {
			main = top
		}
	}
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		p.Files++
		p.Bytes += int64(f.UncompressedSize64)
		top, rest, _ := strings.Cut(f.Name, "/")
		if top != main {
			continue
		}
		switch rest {
		case "level.dat":
			if data := readLimited(f, 4<<20); data != nil {
				p.LevelName, p.LastPlayed = parseLevelDat(data)
			}
		case "icon.png":
			if data := readLimited(f, 256<<10); bytes.HasPrefix(data, []byte("\x89PNG")) {
				p.Icon = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
	}
	return p, nil
}

func readLimited(f *zip.File, limit int64) []byte {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

// parseLevelDat шукає два поля NBT за їхнім заголовком (тип + довжина назви + назва): повний розбір
// NBT для прев'ю не потрібен.
func parseLevelDat(data []byte) (name string, lastPlayed int64) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", 0
	}
	raw, err := io.ReadAll(io.LimitReader(zr, 32<<20))
	if err != nil {
		return "", 0
	}
	if i := bytes.Index(raw, []byte("\x08\x00\x09LevelName")); i >= 0 {
		at := i + 12
		if at+2 <= len(raw) {
			n := int(binary.BigEndian.Uint16(raw[at:]))
			if at+2+n <= len(raw) {
				name = string(raw[at+2 : at+2+n])
			}
		}
	}
	if i := bytes.Index(raw, []byte("\x04\x00\x0aLastPlayed")); i >= 0 {
		at := i + 13
		if at+8 <= len(raw) {
			lastPlayed = int64(binary.BigEndian.Uint64(raw[at:]))
		}
	}
	return name, lastPlayed
}
