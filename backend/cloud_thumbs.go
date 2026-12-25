package main

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/worldedit"
)

// Мініатюри для списку «У хмарі»: вони лежать в описі копії, тож видно їх ще до завантаження.

var cloudThumbs sync.Map // шлях+час+розмір -> data URL

// thumbURL — зменшена картинка як data URL; "" якщо файла немає або це не картинка.
func thumbURL(path string, maxW int, photo bool) string {
	st, err := os.Stat(path)
	if path == "" || err != nil || st.IsDir() || st.Size() > maxImage {
		return ""
	}
	key := path + "|" + strconv.FormatInt(st.ModTime().UnixNano(), 36) + "|" + strconv.Itoa(maxW)
	if v, ok := cloudThumbs.Load(key); ok {
		return v.(string)
	}
	out := ""
	defer func() { cloudThumbs.Store(key, out) }()
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 {
		return ""
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	w := min(cfg.Width, maxW)
	dst := image.NewNRGBA(image.Rect(0, 0, w, max(1, cfg.Height*w/cfg.Width)))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if photo {
		if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 78}) != nil {
			return ""
		}
		out = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		return out
	}
	data, err := worldedit.EncodePNG(dst)
	if err != nil {
		return ""
	}
	out = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
	return out
}

// addCloudArt додає в опис копії іконку, банер і пресетну іконку збірки.
func (a *App) addCloudArt(meta map[string]string, p custompack.Pack) {
	abs := func(path string) string {
		if path == "" || filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(a.packDir(p.ID, ""), path)
	}
	if v := thumbURL(abs(p.IconPath), 96, false); v != "" {
		meta["icon"] = v
	} else if p.Icon != "" {
		meta["preset"] = p.Icon
	}
	if v := thumbURL(abs(p.BackgroundPath), 640, true); v != "" {
		meta["banner"] = v
	}
}
