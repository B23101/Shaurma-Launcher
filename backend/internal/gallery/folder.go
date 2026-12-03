package gallery

import (
	"bytes"
	"encoding/base64"
	"fmt"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/imageconvert"
	"sort"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/fsutil"
)

const (
	thumbnailMaxDim  = 320
	thumbnailQuality = 82
	thumbnailDir     = ".shrm-thumbs"
)

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true}

// Entry — один скриншот у галереї.
type Entry struct {
	FileName    string `json:"fileName"`
	Size        int64  `json:"size"`
	Modified    string `json:"modified"`
	ModifiedTs  int64  `json:"modifiedTs"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
}

// Folder — тека скриншотів однієї збірки.
type Folder struct {
	Dir string
}

// Path повертає повний шлях до файлу в теці й відкидає назви, що виходять за її межі.
func (f Folder) Path(fileName string) (string, error) {
	if fileName == "" || strings.ContainsAny(fileName, `/\`) {
		return "", fmt.Errorf("недопустиме ім'я файлу: %s", fileName)
	}
	clean := filepath.Clean(fileName)
	if clean != fileName || clean == "." || clean == ".." {
		return "", fmt.Errorf("недопустиме ім'я файлу: %s", fileName)
	}
	return filepath.Join(f.Dir, clean), nil
}

// Existing — як Path, але файл має існувати.
func (f Folder) Existing(fileName string) (string, error) {
	abs, err := f.Path(fileName)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err != nil || st.IsDir() {
		return "", fmt.Errorf("скріншот не знайдено: %s", fileName)
	}
	return abs, nil
}

// images повертає файли зображень у теці.
func (f Folder) images() []os.DirEntry {
	files, err := os.ReadDir(f.Dir)
	if err != nil {
		return nil
	}
	out := files[:0]
	for _, e := range files {
		if !e.IsDir() && imageExts[strings.ToLower(filepath.Ext(e.Name()))] {
			out = append(out, e)
		}
	}
	return out
}

func (f Folder) entry(e os.DirEntry, meta Meta) (Entry, bool) {
	info, err := e.Info()
	if err != nil {
		return Entry{}, false
	}
	w, h, _ := imageSize(filepath.Join(f.Dir, e.Name()))
	return Entry{
		FileName:    e.Name(),
		Size:        info.Size(),
		Modified:    info.ModTime().Format(time.RFC3339),
		ModifiedTs:  info.ModTime().UnixMilli(),
		Title:       meta.Title,
		Description: meta.Description,
		Width:       w,
		Height:      h,
	}, true
}

// List повертає всі скриншоти, найновіші першими.
func (f Folder) List(meta map[string]Meta) []Entry {
	files := f.images()
	out := make([]Entry, 0, len(files))
	for _, e := range files {
		if en, ok := f.entry(e, meta[e.Name()]); ok {
			out = append(out, en)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModifiedTs > out[j].ModifiedTs })
	return out
}

// Signature — «кількість:час_останньої_зміни»; змінюється, коли скриншоти додаються або замінюються.
func (f Folder) Signature() string {
	n := 0
	var latest int64
	for _, e := range f.images() {
		n++
		if info, err := e.Info(); err == nil && info.ModTime().UnixMilli() > latest {
			latest = info.ModTime().UnixMilli()
		}
	}
	return strconv.Itoa(n) + ":" + strconv.FormatInt(latest, 10)
}

// NewSince updates seen (file name → modified time) and returns files that were not in it.
// З baseline лише запам'ятовує наявні файли.
func (f Folder) NewSince(seen map[string]int64, baseline bool, meta func(string) Meta) []Entry {
	var added []Entry
	current := map[string]bool{}
	for _, e := range f.images() {
		current[e.Name()] = true
		if _, known := seen[e.Name()]; known {
			continue
		}
		if baseline {
			seen[e.Name()] = 0
			continue
		}
		en, ok := f.entry(e, meta(e.Name()))
		if !ok {
			continue
		}
		seen[e.Name()] = en.ModifiedTs
		added = append(added, en)
	}
	for name := range seen {
		if !current[name] {
			delete(seen, name)
		}
	}
	return added
}

func imageSize(path string) (w, h int, ok bool) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

// Thumbnail повертає закешовану JPEG-мініатюру скриншоту як data: URL.
func (f Folder) Thumbnail(fileName string) (string, error) {
	abs, err := f.Existing(fileName)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	cacheDir := filepath.Join(f.Dir, thumbnailDir)
	cachePath := filepath.Join(cacheDir, fmt.Sprintf("%s.%d.jpg", fileName, st.ModTime().UnixNano()))
	if data, err := os.ReadFile(cachePath); err == nil {
		return jpegDataURL(data), nil
	}
	file, err := os.Open(abs)
	if err != nil {
		return "", fmt.Errorf("не вдалось відкрити скріншот: %w", err)
	}
	img, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		return "", fmt.Errorf("не вдалось декодувати зображення: %w", err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, imageconvert.ResizeToFit(img, thumbnailMaxDim), &jpeg.Options{Quality: thumbnailQuality}); err != nil {
		return "", fmt.Errorf("не вдалось закодувати мініатюру: %w", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err == nil {
		_ = os.WriteFile(cachePath, buf.Bytes(), 0o644)
	}
	return jpegDataURL(buf.Bytes()), nil
}

func jpegDataURL(data []byte) string {
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
}

func (f Folder) dropThumbnails(fileName string) {
	cacheDir := filepath.Join(f.Dir, thumbnailDir)
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	prefix := fileName + "."
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			_ = os.Remove(filepath.Join(cacheDir, e.Name()))
		}
	}
}

// Rename перейменовує скриншот (без розширення в новій назві лишає старе) і повертає підсумкову назву.
func (f Folder) Rename(fileName, newName string) (string, error) {
	oldAbs, err := f.Existing(fileName)
	if err != nil {
		return "", err
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return "", fmt.Errorf("порожня назва")
	}
	if filepath.Ext(newName) == "" {
		newName += filepath.Ext(fileName)
	}
	validated, err := fsutil.ValidateFileName(newName)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(validated, fileName) && fsutil.NameExistsIn(f.Dir, validated) {
		return "", fmt.Errorf("файл з такою назвою вже існує")
	}
	newAbs, err := f.Path(validated)
	if err != nil {
		return "", err
	}
	if err := os.Rename(oldAbs, newAbs); err != nil {
		return "", fmt.Errorf("не вдалось перейменувати: %w", err)
	}
	f.dropThumbnails(fileName)
	return validated, nil
}

// Delete видаляє скриншот і його мініатюри.
func (f Folder) Delete(fileName string) error {
	abs, err := f.Path(fileName)
	if err != nil {
		return err
	}
	if err := os.Remove(abs); err != nil {
		return fmt.Errorf("не вдалось видалити скріншот: %w", err)
	}
	f.dropThumbnails(fileName)
	return nil
}

// Overwrite замінює скриншот відредагованою картинкою у PNG.
func (f Folder) Overwrite(fileName string, img image.Image) error {
	abs, err := f.Existing(fileName)
	if err != nil {
		return err
	}
	tmp := abs + ".tmp"
	if err := writePNG(tmp, img); err != nil {
		return err
	}
	if err := os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("не вдалось перезаписати скріншот: %w", err)
	}
	f.dropThumbnails(fileName)
	return nil
}

// CopyName підбирає вільну назву «<назва>-edited.png» для копії скриншоту.
func (f Folder) CopyName(fileName string) string {
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	name := base + "-edited.png"
	for i := 2; i <= 999 && fsutil.NameExistsIn(f.Dir, name); i++ {
		name = fmt.Sprintf("%s-edited-%d.png", base, i)
	}
	return name
}

// SaveCopy зберігає відредаговану картинку в target у PNG.
func (f Folder) SaveCopy(target string, img image.Image) error {
	if err := writePNG(target, img); err != nil {
		return err
	}
	if filepath.Dir(target) == f.Dir {
		f.dropThumbnails(filepath.Base(target))
	}
	return nil
}

func writePNG(path string, img image.Image) error {
	out, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("не вдалось створити файл: %w", err)
	}
	if err := png.Encode(out, img); err != nil {
		out.Close()
		_ = os.Remove(path)
		return fmt.Errorf("не вдалось закодувати зображення: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// Decode читає файл зображення.
func Decode(path string) (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("не вдалось прочитати скріншот: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("не вдалось декодувати зображення: %w", err)
	}
	return img, nil
}

// DecodeDataURL розкодовує «data:image/...;base64,» у зображення.
func DecodeDataURL(dataURL string) (image.Image, error) {
	idx := strings.Index(dataURL, ",")
	if !strings.HasPrefix(dataURL, "data:") || idx < 0 {
		return nil, fmt.Errorf("недопустимий формат data URL")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[idx+1:])
	if err != nil {
		return nil, fmt.Errorf("не вдалось декодувати base64: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("не вдалось декодувати зображення: %w", err)
	}
	return img, nil
}
