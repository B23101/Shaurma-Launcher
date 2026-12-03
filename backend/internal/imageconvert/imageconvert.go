// Пакет imageconvert — конвертація зображень та витяг домінантного кольору.
package imageconvert

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Ліміти завантаження зовнішніх зображень.
const (
	maxFetchImageBytes = 10 << 20
	maxFetchImageSide  = 8192
)

var fetchImageClient = &http.Client{Timeout: 20 * time.Second}

// ToPNG читає зображення.
func ToPNG(src io.Reader, dst io.Writer) error {
	img, _, err := image.Decode(src)
	if err != nil {
		return fmt.Errorf("не вдалося декодувати зображення: %w", err)
	}
	return png.Encode(dst, img)
}

// ConvertFileToPNG читає файл зображення будь-якого підтримуваного формату і зберігає PNG поруч із зазначеним шляхом.
func ConvertFileToPNG(srcPath, dstPath string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer out.Close()
	return ToPNG(in, out)
}

// NormalizeIconFile перетворює файл іконки у PNG: якщо файл уже PNG — лишає як є, інакше конвертує.
func NormalizeIconFile(srcPath string) (string, error) {
	if strings.EqualFold(ext(srcPath), ".png") {
		if data, err := os.ReadFile(srcPath); err == nil && len(data) >= 8 &&
			bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
			return srcPath, nil
		}
	}
	dst := strings.TrimSuffix(srcPath, ext(srcPath)) + ".png"
	if err := ConvertFileToPNG(srcPath, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func ext(p string) string {
	i := strings.LastIndexByte(p, '.')
	if i < 0 {
		return ""
	}
	return strings.ToLower(p[i:])
}

// DominantColor повертає домінантний.
func DominantColor(src io.Reader) string {
	img, _, err := image.Decode(src)
	if err != nil {
		return ""
	}
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return ""
	}
	thumb := image.NewRGBA(image.Rect(0, 0, 32, 32))
	draw.CatmullRom.Scale(thumb, thumb.Bounds(), img, bounds, draw.Over, nil)

	type cluster struct {
		count      int
		r, g, b, a int64
	}
	hist := map[uint32]*cluster{}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			c := thumb.RGBAAt(x, y)
			if c.A < 128 {
				continue
			}
			q := uint32(c.R>>4)<<8 | uint32(c.G>>4)<<4 | uint32(c.B>>4)
			cl := hist[q]
			if cl == nil {
				cl = &cluster{}
				hist[q] = cl
			}
			cl.count++
			cl.r += int64(c.R)
			cl.g += int64(c.G)
			cl.b += int64(c.B)
			cl.a += int64(c.A)
		}
	}
	if len(hist) == 0 {
		return ""
	}
	clusters := make([]*cluster, 0, len(hist))
	for _, cl := range hist {
		clusters = append(clusters, cl)
	}
	sort.Slice(clusters, func(i, j int) bool { return clusters[i].count > clusters[j].count })

	best := clusters[0]
	for _, cl := range clusters {
		r := float64(cl.r) / float64(cl.count)
		g := float64(cl.g) / float64(cl.count)
		b := float64(cl.b) / float64(cl.count)
		maxc, minc := r, r
		if g > maxc {
			maxc = g
		}
		if b > maxc {
			maxc = b
		}
		if g < minc {
			minc = g
		}
		if b < minc {
			minc = b
		}
		if (maxc-minc) > 38 || cl.count >= best.count {
			best = cl
			if (maxc - minc) > 38 {
				break
			}
		}
	}
	r := best.r / int64(best.count)
	g := best.g / int64(best.count)
	b := best.b / int64(best.count)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// DominantColorFile — обгортка DominantColor для файлу на диску.
func DominantColorFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	return DominantColor(f)
}

// FetchIconToPNG завантажує іконку за URL у файл <dir>/icon.<ext>.
func FetchIconToPNG(url, dir string) (string, string) {
	path := FetchImageToPNG(url, dir, "icon")
	if path == "" {
		return "", ""
	}
	return path, DominantColorFile(path)
}

// FetchImageToPNG — те саме завантаження+нормалізація.
func FetchImageToPNG(url, dir, baseName string) string {
	if url == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		log.Printf("imageconvert: відхилено не-https URL для %q", baseName)
		return ""
	}
	resp, err := fetchImageClient.Get(url)
	if err != nil {
		log.Printf("imageconvert: не вдалося завантажити %q (%s): %v", baseName, url, err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("imageconvert: %q (%s) відповів HTTP %d", baseName, url, resp.StatusCode)
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchImageBytes+1))
	if err == nil && int64(len(data)) > maxFetchImageBytes {
		log.Printf("imageconvert: %q завеликий (> %d байт)", baseName, maxFetchImageBytes)
		return ""
	}
	if cfg, _, cerr := image.DecodeConfig(bytes.NewReader(data)); cerr == nil && (cfg.Width > maxFetchImageSide || cfg.Height > maxFetchImageSide) {
		log.Printf("imageconvert: %q має завеликі розміри %dx%d", baseName, cfg.Width, cfg.Height)
		return ""
	}
	if err != nil || len(data) == 0 {
		log.Printf("imageconvert: порожнє або пошкоджене тіло відповіді для %q (%s): %v", baseName, url, err)
		return ""
	}

	ext := guessExt(data)
	rawPath := filepath.Join(dir, baseName+"-raw"+ext)
	if err := os.WriteFile(rawPath, data, 0644); err != nil {
		log.Printf("imageconvert: не вдалося записати %q: %v", rawPath, err)
		return ""
	}

	if ext == ".webp" || ext == ".gif" {
		finalPath := filepath.Join(dir, baseName+ext)
		if err := os.Rename(rawPath, finalPath); err != nil {
			log.Printf("imageconvert: не вдалося перейменувати %q → %q: %v", rawPath, finalPath, err)
			return rawPath
		}
		if ext == ".gif" {
			NormalizeGIFLoopInfinite(finalPath)
		}
		return finalPath
	}

	pngPath, err := NormalizeIconFile(rawPath)
	if err != nil {
		log.Printf("imageconvert: не вдалося нормалізувати %q у PNG: %v", rawPath, err)
		os.Remove(rawPath)
		return ""
	}
	finalPath := filepath.Join(dir, baseName+".png")
	if pngPath != finalPath {
		if err := os.Rename(pngPath, finalPath); err != nil {
			log.Printf("imageconvert: не вдалося перейменувати %q → %q: %v", pngPath, finalPath, err)
			return pngPath
		}
		pngPath = finalPath
	}
	if rawPath != finalPath {
		os.Remove(rawPath)
	}
	return pngPath
}

// NormalizeGIFLoopInfinite переписує GIF так, щоб він відтворювався нескінченно.
func NormalizeGIFLoopInfinite(path string) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 16 || !bytes.Equal(data[:6], []byte{'G', 'I', 'F', '8', '7', 'a'}) && !bytes.Equal(data[:6], []byte{'G', 'I', 'F', '8', '9', 'a'}) {
		return
	}
	const ns = "NETSCAPE2.0"
	for i := 0; i+len(ns)+4 < len(data); i++ {
		if string(data[i:i+len(ns)]) != ns {
			continue
		}
		if i >= 3 && data[i-3] == 0x21 && data[i-2] == 0xFF && data[i-1] == 0x0B &&
			data[i+len(ns)] == 0x03 && data[i+len(ns)+1] == 0x01 {
			data[i+len(ns)+2] = 0x00
			data[i+len(ns)+3] = 0x00
			_ = os.WriteFile(path, data, 0644)
			return
		}
	}
}

// ResizePNGToFit повертає PNG-байти, зменшені так, щоб жодна сторона не перевищувала maxSide.
func ResizePNGToFit(data []byte, maxSide int) []byte {
	if maxSide <= 0 || len(data) == 0 {
		return data
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	if b := img.Bounds(); b.Dx() <= maxSide && b.Dy() <= maxSide {
		return data
	}
	dst := ResizeToFit(img, maxSide)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return data
	}
	return buf.Bytes()
}

// ResizeToFit scales the image down so neither side exceeds maxSide, keeping proportions.
func ResizeToFit(img image.Image, maxSide int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return img
	}
	nw, nh := maxSide, maxSide
	if w >= h {
		nh = max(1, h*maxSide/w)
	} else {
		nw = max(1, w*maxSide/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

// guessExt визначає розширення за першими байтами (PNG/JPEG/WebP/GIF).
func guessExt(data []byte) string {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return ".png"
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return ".jpg"
	}
	if len(data) >= 4 && data[0] == 'R' && data[1] == 'I' && data[2] == 'F' && data[3] == 'F' {
		return ".webp"
	}
	if len(data) >= 6 && string(data[:6]) == "GIF89a" {
		return ".gif"
	}
	return ".png"
}
