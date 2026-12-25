package custompack

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/packdir"
	"shaurma-launcher-backend/internal/pathlink"
	"strings"

	"shaurma-launcher-backend/internal/imageconvert"
	"shaurma-launcher-backend/internal/safedel"
)

// CreateParams — усі поля з форми "Нова збірка → Вручну".
type CreateParams struct {
	Name              string
	Description       string
	IconSrcPath       string
	BackgroundSrcPath string
	BackgroundRemove  bool
	Icon              string
	IconChanged       bool
	Color             string

	Location string

	MCVersion     string
	Loader        Loader
	LoaderVersion string

	UseCustomRAM bool
	MinRAMMB     int
	MaxRAMMB     int

	UseSeparateJava bool
	JavaPath        string
}

// PacksDir — тека, де живуть теки кастомних збірок.
func PacksDir(instanceDir string) string { return instanceDir }

// DefaultPackName — назва збірки за замовчуванням.
func DefaultPackName(loader Loader, loaderVersion, mcVersion string) string {
	name := ""
	switch loader {
	case LoaderFabric:
		name = "Fabric"
	case LoaderForge:
		name = "Forge"
	case LoaderNeoForge:
		name = "NeoForge"
	case LoaderQuilt:
		name = "Quilt"
	default:
		name = ""
	}
	if name != "" {
		if v := strings.TrimSpace(loaderVersion); v != "" {
			return name + " " + v
		}
		return name
	}
	if v := strings.TrimSpace(mcVersion); v != "" {
		return v
	}
	return ""
}

// Create створює нову кастомну збірку.
func Create(store *Store, instanceDir string, p CreateParams) (Pack, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		if p.Loader == "" {
			p.Loader = LoaderVanilla
		}
		name = DefaultPackName(p.Loader, p.LoaderVersion, p.MCVersion)
	}
	if name == "" {
		return Pack{}, fmt.Errorf("назва збірки не може бути порожньою")
	}
	if strings.TrimSpace(p.MCVersion) == "" {
		return Pack{}, fmt.Errorf("не обрано версію Minecraft")
	}
	if p.Loader == "" {
		p.Loader = LoaderVanilla
	}
	if p.Loader != LoaderVanilla && strings.TrimSpace(p.LoaderVersion) == "" {
		return Pack{}, fmt.Errorf("не обрано версію лоадера %s", p.Loader)
	}

	id := store.UniqueID(name)
	packDir := filepath.Join(instanceDir, id)
	location := ""
	if loc := strings.TrimSpace(p.Location); loc != "" {
		abs, err := prepareLocation(loc)
		if err != nil {
			return Pack{}, err
		}
		if err := os.MkdirAll(instanceDir, 0755); err != nil {
			return Pack{}, fmt.Errorf("не вдалося створити теку збірок: %w", err)
		}
		if err := pathlink.MakeDirLink(packDir, abs); err != nil {
			return Pack{}, fmt.Errorf("не вдалося прив'язати теку збірки: %w", err)
		}
		location = abs
	}
	if err := os.MkdirAll(packDir, 0755); err != nil {
		return Pack{}, fmt.Errorf("не вдалося створити теку збірки: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(packDir, ".minecraft"), 0755); err != nil {
		return Pack{}, fmt.Errorf("не вдалося створити .minecraft: %w", err)
	}

	pack := Pack{
		ID:              id,
		Name:            name,
		Description:     strings.TrimSpace(p.Description),
		Icon:            p.Icon,
		Color:           p.Color,
		MCVersion:       strings.TrimSpace(p.MCVersion),
		Loader:          string(p.Loader),
		LoaderVersion:   strings.TrimSpace(p.LoaderVersion),
		UseCustomRAM:    p.UseCustomRAM,
		MinRAMMB:        p.MinRAMMB,
		MaxRAMMB:        p.MaxRAMMB,
		UseSeparateJava: p.UseSeparateJava,
		JavaPath:        p.JavaPath,
		Source:          "manual",
		Location:        location,
	}

	if p.IconSrcPath != "" {
		dst, err := copyAssetInto(packDir, "icon", p.IconSrcPath)
		if err == nil {
			pack.IconPath = dst
		}
	}
	if p.BackgroundSrcPath != "" {
		dst, err := copyAssetInto(packDir, "background", p.BackgroundSrcPath)
		if err == nil {
			pack.BackgroundPath = dst
		}
	}

	if err := store.Save(pack); err != nil {
		return Pack{}, fmt.Errorf("не вдалося зберегти збірку: %w", err)
	}
	return pack, nil
}

// Update редагує вже створену кастомну збірку (сторінка редагування — ті самі поля, без зміни ID/теки на диску).
func Update(store *Store, instanceDir, id string, p CreateParams) (Pack, error) {
	if _, ok := store.Get(id); !ok {
		return Pack{}, fmt.Errorf("збірку не знайдено: %s", id)
	}
	packDir := packdir.Dir(instanceDir, id)
	name := strings.TrimSpace(p.Name)

	var newIconPath, newBgPath string
	if p.IconSrcPath != "" {
		if dst, err := copyAssetInto(packDir, "icon", p.IconSrcPath); err == nil {
			newIconPath = dst
		}
	}
	if !p.BackgroundRemove && p.BackgroundSrcPath != "" {
		if dst, err := copyAssetInto(packDir, "background", p.BackgroundSrcPath); err == nil {
			newBgPath = dst
		}
	}

	pack, found, err := store.Update(id, func(existing *Pack) error {
		if name != "" {
			existing.Name = name
		}
		existing.Description = strings.TrimSpace(p.Description)
		if p.IconChanged {
			existing.Icon = p.Icon
			if p.Icon != "" && p.IconSrcPath == "" {
				if existing.IconPath != "" {
					_ = os.Remove(filepath.Join(packDir, existing.IconPath))
				}
				existing.IconPath = ""
			}
		}
		if p.Color != "" {
			existing.Color = p.Color
		}
		if strings.TrimSpace(p.MCVersion) != "" {
			existing.MCVersion = strings.TrimSpace(p.MCVersion)
		}
		if p.Loader != "" {
			existing.Loader = string(p.Loader)
		}
		existing.LoaderVersion = strings.TrimSpace(p.LoaderVersion)
		if Loader(existing.Loader) != LoaderVanilla && existing.LoaderVersion == "" {
			return fmt.Errorf("не обрано версію лоадера %s", existing.Loader)
		}
		existing.UseCustomRAM = p.UseCustomRAM
		existing.MinRAMMB = p.MinRAMMB
		existing.MaxRAMMB = p.MaxRAMMB
		existing.UseSeparateJava = p.UseSeparateJava
		existing.JavaPath = p.JavaPath

		if newIconPath != "" {
			existing.IconPath = newIconPath
		}
		if p.BackgroundRemove {
			if existing.BackgroundPath != "" {
				_ = os.Remove(filepath.Join(packDir, existing.BackgroundPath))
			}
			existing.BackgroundPath = ""
		} else if newBgPath != "" {
			existing.BackgroundPath = newBgPath
		}
		return nil
	})
	if !found {
		return Pack{}, fmt.Errorf("збірку не знайдено: %s", id)
	}
	if err != nil {
		return Pack{}, err
	}
	return pack, nil
}

// Delete видаляє кастомну збірку: запис зі Store + всю теку на диску.
func Delete(store *Store, instanceDir, id string) error {
	if err := store.Delete(id); err != nil {
		return err
	}
	packDir := packdir.Dir(instanceDir, id)
	if pathlink.IsLink(packDir) {
		if real := pathlink.Resolve(packDir); real != packDir {
			if err := safedel.RemoveAll(real); err != nil {
				return err
			}
		}
		return os.Remove(packDir)
	}
	return safedel.RemoveAll(packDir)
}

// copyAssetInto копіює файл іконки/фону в теку збірки під фіксованим іменем (зберігаючи розширення).
func copyAssetInto(packDir, baseName, srcPath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == "" {
		ext = ".png"
	}
	dst := filepath.Join(packDir, baseName+ext)
	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return "", err
	}
	if ext == ".gif" {
		imageconvert.NormalizeGIFLoopInfinite(dst)
	}
	return baseName + ext, nil
}

// prepareLocation перевіряє обрану теку збірки: абсолютна, нова або порожня.
func prepareLocation(loc string) (string, error) {
	abs, err := filepath.Abs(loc)
	if err != nil {
		return "", fmt.Errorf("некоректний шлях: %w", err)
	}
	if filepath.Dir(abs) == abs {
		return "", fmt.Errorf("не можна обрати корінь диска")
	}
	if entries, err := os.ReadDir(abs); err == nil {
		if len(entries) > 0 {
			return "", fmt.Errorf("тека %s не порожня — оберіть порожню або нову", abs)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("тека недоступна: %w", err)
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return "", fmt.Errorf("не вдалося створити теку: %w", err)
	}
	return abs, nil
}
