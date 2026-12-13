package minecraft

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/model"
	"strings"
)

// legacyAssetIndex — індекс асетів старих версій: virtual (1.6–1.7.2) або map_to_resources (до 1.6).
type legacyAssetIndex struct {
	Virtual        bool `json:"virtual"`
	MapToResources bool `json:"map_to_resources"`
	Objects        map[string]struct {
		Hash string `json:"hash"`
		Size int64  `json:"size"`
	} `json:"objects"`
}

// prepareLegacyAssets розкладає асети старих версій туди, де їх шукає гра, і повертає теку для --assetsDir.
// Для сучасних індексів повертає "" (гра сама читає objects/ за індексом).
func prepareLegacyAssets(mcBase, indexID, gameDir string) (string, error) {
	if indexID == "" {
		return "", nil
	}
	assetsDir := filepath.Join(mcBase, "assets")
	data, err := os.ReadFile(filepath.Join(assetsDir, "indexes", indexID+".json"))
	if err != nil {
		return "", nil
	}
	var idx legacyAssetIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return "", fmt.Errorf("asset index %s: %w", indexID, err)
	}
	if !idx.Virtual && !idx.MapToResources {
		return "", nil
	}
	target := filepath.Join(assetsDir, "virtual", indexID)
	if idx.MapToResources {
		target = filepath.Join(gameDir, "resources")
	}
	objects := filepath.Join(assetsDir, "objects")
	for name, obj := range idx.Objects {
		if len(obj.Hash) < 2 {
			continue
		}
		rel := filepath.FromSlash(name)
		if filepath.IsAbs(rel) || strings.HasPrefix(filepath.Clean(rel), "..") {
			continue
		}
		dst := filepath.Join(target, rel)
		if st, err := os.Stat(dst); err == nil && st.Size() == obj.Size {
			continue
		}
		src := filepath.Join(objects, obj.Hash[:2], obj.Hash)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		_ = os.Remove(dst)
		if os.Link(src, dst) == nil {
			continue
		}
		if err := copyPlainFile(src, dst); err != nil {
			return "", err
		}
	}
	return target, nil
}

func copyPlainFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// IsLegacyOnlineVersion — версії, що ходять на вимкнені сервіси Mojang (skins.minecraft.net,
// session.minecraft.net, s3 MinecraftResources): усе до 1.7.6, а також alpha/beta/classic/infdev.
func IsLegacyOnlineVersion(mcVersion string) bool {
	v := strings.ToLower(strings.TrimSpace(mcVersion))
	if v == "" {
		return false
	}
	for _, p := range []string{"a1.", "b1.", "c0.", "inf-", "rd-", "in-"} {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	var year, week int
	var suffix string
	if n, _ := fmt.Sscanf(v, "%2dw%2d%s", &year, &week, &suffix); n >= 2 {
		return year < 14 || (year == 14 && week <= 10)
	}
	base := v
	if i := strings.IndexAny(base, "- "); i > 0 {
		base = base[:i]
	}
	parts := strings.Split(base, ".")
	nums := make([]int, 3)
	for i := 0; i < len(parts) && i < 3; i++ {
		if _, err := fmt.Sscanf(parts[i], "%d", &nums[i]); err != nil {
			return false
		}
	}
	if nums[0] != 1 {
		return false
	}
	if nums[1] != 7 {
		return nums[1] < 7
	}
	return nums[2] < 6
}

// legacySession — значення ${auth_session} для старих версій: token:<accessToken>:<uuid без дефісів>.
func legacySession(acc model.Account) string {
	if acc.AccessToken == "" {
		return "-"
	}
	return "token:" + acc.AccessToken + ":" + strings.ReplaceAll(acc.UUID, "-", "")
}

func firstNonEmptyArg(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
