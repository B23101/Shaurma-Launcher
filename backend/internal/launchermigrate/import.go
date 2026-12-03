package launchermigrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/imageconvert"
)

// SuggestStyle — колбек призначення стилю збірці без PNG-іконки (пресет-іконка + колір).
type SuggestStyle func(name, mcVersion, loader string) (icon, color string)

// ImportOptions — параметри імпорту однієї збірки.
type ImportOptions struct {
	Store       *custompack.Store
	InstanceDir string
	Suggest     SuggestStyle
	OnProgress  func(p ImportProgress)
}

// ImportProgress — прогрес імпорту одної збірки.
type ImportProgress struct {
	Launcher   string `json:"launcher"`
	PackID     string `json:"packId"`
	PackName   string `json:"packName"`
	Stage      string `json:"stage"`
	FilesDone  int    `json:"filesDone"`
	FilesTotal int    `json:"filesTotal"`
	NewPackID  string `json:"newPackId,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (o *ImportOptions) progress(p ImportProgress) {
	if o.OnProgress != nil {
		o.OnProgress(p)
	}
}

// Import переносить збірку pack з іншого лаунчера у Shaurma Launcher.
func Import(pack Pack, opts ImportOptions) (custompack.Pack, error) {
	if opts.Store == nil {
		return custompack.Pack{}, fmt.Errorf("внутрішня помилка: реєстр збірок не задано")
	}
	if pack.GameDir == "" || !dirExists(pack.GameDir) {
		return custompack.Pack{}, fmt.Errorf("теку гри не знайдено: %s", pack.GameDir)
	}

	name := firstNonEmpty(pack.Name, pack.ID, "Перенесена збірка")
	id, displayName := opts.Store.UniqueIDAndName(name)

	o := opts
	o.progress(ImportProgress{PackID: pack.ID, PackName: pack.Name, Stage: "copying"})

	packDir := filepath.Join(opts.InstanceDir, id)
	gameDir := filepath.Join(packDir, ".minecraft")

	total := countFiles(pack.GameDir)
	done, err := copyGameDirCounted(pack.GameDir, gameDir, total, func(n int) {
		o.progress(ImportProgress{
			PackID: pack.PackID(), PackName: pack.Name, Stage: "copying",
			FilesDone: n, FilesTotal: total,
		})
	})
	if err != nil {
		return custompack.Pack{}, fmt.Errorf("копіювання файлів гри: %w", err)
	}
	_ = done

	iconPath := ""
	presetIcon := ""
	color := ""
	o.progress(ImportProgress{PackID: pack.PackID(), PackName: pack.Name, Stage: "icon", FilesDone: total, FilesTotal: total})
	if pack.IconPath != "" && fileExists(pack.IconPath) {
		iconPath = copyIcon(pack.IconPath, packDir)
		if iconPath != "" {
			color = imageconvert.DominantColorFile(iconPath)
		}
	} else {
		presetIcon, color = o.suggestStyle(pack.Name, pack.MCVersion, pack.Loader)
	}
	presetIcon = normalizePresetIcon(presetIcon)

	p := custompack.Pack{
		ID:            id,
		Name:          displayName,
		IconPath:      iconPath,
		Icon:          presetIcon,
		Color:         color,
		MCVersion:     pack.MCVersion,
		Loader:        pack.Loader,
		LoaderVersion: pack.LoaderVersion,
		UseCustomRAM:  pack.MaxRAMMB > 0,
		MinRAMMB:      pack.MinRAMMB,
		MaxRAMMB:      pack.MaxRAMMB,
		JavaPath:      pack.JavaPath,
		Source:        "migrated",
		MigratedFrom:  &custompack.MigrationOrigin{Kind: string(pack.LauncherKind()), ID: pack.ID},
	}
	p.UseSeparateJava = pack.JavaPath != "" && dirExists(pack.JavaPath)

	if err := opts.Store.Save(p); err != nil {
		return custompack.Pack{}, fmt.Errorf("збереження збірки: %w", err)
	}

	o.progress(ImportProgress{
		PackID: pack.PackID(), PackName: pack.Name, Stage: "done",
		FilesDone: total, FilesTotal: total, NewPackID: id,
	})
	return p, nil
}

func (o ImportOptions) suggestStyle(name, mcVersion, loader string) (icon, color string) {
	if o.Suggest != nil {
		return o.Suggest(name, mcVersion, loader)
	}
	return fallbackStyle(name)
}

// fallbackStyle — детермінований вибір пресет-іконки і кольору за назвою збірки (без ШІ).
func fallbackStyle(name string) (string, string) {
	presets := []string{"puzzle", "star", "diamond", "crown", "flame", "bolt", "sword", "shield", "rocket", "planet", "moon", "sun", "ghost", "alien", "robot", "cat", "dog", "bug", "target", "skull"}
	colors := []string{"#ff8a00", "#4fc3f7", "#81c784", "#ff8a65", "#ba68c8", "#fff176", "#f06292", "#aed581", "#4dd0e1", "#ffd54f"}
	h := fnv32(name)
	return presets[h%uint32(len(presets))], colors[(h/7)%uint32(len(colors))]
}

// normalizePresetIcon приводить ключ пресет-іконки до формату, який рендерить фронтенд.
func normalizePresetIcon(icon string) string {
	key := strings.TrimPrefix(icon, "ti-")
	for _, p := range presetIconKeys {
		if key == p {
			return "ti-" + key
		}
	}
	return ""
}

// presetIconKeys — всі пресети, які знає лаунчер (ті самі, що у CreatePackPage та shortcuts.PresetIconGlyphs).
var presetIconKeys = []string{
	"puzzle", "star", "heart", "diamond", "crown", "skull", "flame", "bolt",
	"sword", "shield", "axe", "target", "ghost", "alien", "robot", "brain",
	"cat", "dog", "bug", "rocket", "planet", "moon", "sun", "snowflake",
	"dragon", "fish", "spider", "paw", "bone", "feather",
	"leaf", "tree", "mushroom", "flower", "cactus", "clover",
	"apple", "cherry", "pizza", "coffee", "beer", "cake",
	"candy", "cookie", "ice-cream", "egg", "cheese", "salad",
	"bow", "bomb", "droplet", "helmet", "gavel", "swords",
	"plane", "car", "bike", "truck", "bus", "train", "ship", "anchor",
	"map", "compass", "key", "lock", "tower",
	"trophy", "medal", "award", "flag", "chess", "dice",
	"pokeball", "wand", "meteor", "comet", "galaxy", "space",
	"cloud", "cloud-rain", "cloud-snow", "umbrella", "sunrise", "sunset", "moon-stars",
	"home", "building", "fence", "palette", "brush", "paint",
	"pencil", "ruler", "calculator", "cpu", "wallet", "coins",
	"device-gamepad", "device-desktop", "device-laptop", "device-mobile",
}

// PackID повертає ID збірки у старому лаунчері (для подій прогресу).
func (p Pack) PackID() string { return p.ID }

// LauncherKind повертає тип лаунчера, з якого походить збірка (Kind заповнюється сканером: prism | modrinth).
func (p Pack) LauncherKind() LauncherKind { return p.Kind }

// copyIcon копіює іконку іншого лаунчера у теку збірки під фіксованим іменем icon.<ext>.
func copyIcon(src, packDir string) string {
	ext := strings.ToLower(filepath.Ext(src))
	if ext == "" || (ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp") {
		ext = ".png"
	}
	dst := filepath.Join(packDir, "icon"+ext)
	in, err := os.Open(src)
	if err != nil {
		return ""
	}
	defer in.Close()
	if err := os.MkdirAll(packDir, 0755); err != nil {
		return ""
	}
	out, err := os.Create(dst)
	if err != nil {
		return ""
	}
	defer out.Close()
	if _, err := copyStream(out, in); err != nil {
		os.Remove(dst)
		return ""
	}
	return "icon" + ext
}

// countFiles рахує кількість файлів у теці (без урахування кешів) — для чесного прогресу копіювання.
func countFiles(root string) int {
	n := 0
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || CacheExcluded(filepath.ToSlash(rel)) {
			return nil
		}
		n++
		return nil
	})
	return n
}

// copyGameDirCounted — CopyGameDir з лічильником прогресу.
func copyGameDirCounted(src, dst string, total int, onFile func(n int)) (int, error) {
	if err := os.MkdirAll(dst, 0755); err != nil {
		return 0, err
	}
	count := 0
	var firstErr error
	filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || rel == "." {
			return nil
		}
		if CacheExcluded(filepath.ToSlash(rel)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if err := copyFile(path, filepath.Join(dst, rel)); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		count++
		if onFile != nil {
			onFile(count)
		}
		return nil
	})
	return count, firstErr
}
