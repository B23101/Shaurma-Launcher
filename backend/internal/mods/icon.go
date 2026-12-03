package mods

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"path/filepath"
	"shaurma-launcher-backend/internal/imagemime"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	iconMaxSourceBytes = 1 << 20

	iconKeepAsIsBytes = 8 << 10

	iconMaxSide = 64
)

// readZipFileDataURL повертає data-URL іконки з файлу всередині jar.
func readZipFileDataURL(f *zip.File) string {
	if f.UncompressedSize64 > iconMaxSourceBytes {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, iconMaxSourceBytes+1))
	if err != nil || len(data) == 0 || len(data) > iconMaxSourceBytes {
		return ""
	}

	ext := strings.ToLower(filepath.Ext(f.Name))

	if ext == ".svg" {
		if len(data) > iconKeepAsIsBytes {
			return ""
		}
		return dataURL("image/svg+xml", data)
	}

	if len(data) <= iconKeepAsIsBytes {
		return dataURL(imagemime.ByExt(ext, "image/png"), data)
	}

	if thumb := thumbnailPNG(data); len(thumb) > 0 && len(thumb) < len(data) {
		return dataURL("image/png", thumb)
	}

	if len(data) <= 64<<10 {
		return dataURL(imagemime.ByExt(ext, "image/png"), data)
	}
	return ""
}

// thumbnailPNG зменшує зображення до iconMaxSide по більшій стороні і повертає PNG-байти.
func thumbnailPNG(data []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	if w > iconMaxSide || h > iconMaxSide {
		if w >= h {
			h = h * iconMaxSide / w
			w = iconMaxSide
		} else {
			w = w * iconMaxSide / h
			h = iconMaxSide
		}
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		img = dst
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func dataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}
