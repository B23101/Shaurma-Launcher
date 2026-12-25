// Package modmatch — порівняння модів без мережі: версії, сумісність лоадерів, пошук за назвою, дублікати, посилання.
package modmatch

import (
	"encoding/hex"
	"regexp"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/versions"
	"sort"
	"strings"
	"unicode/utf8"
)

// LoadersCompatible — чи підходить мод з лоадером modLoader до збірки з buildLoader.
func LoadersCompatible(buildLoader, modLoader string, connectorPresent bool) bool {
	if buildLoader == modLoader {
		return true
	}
	if buildLoader == "quilt" && modLoader == "fabric" {
		return true
	}
	if connectorPresent && (buildLoader == "forge" || buildLoader == "neoforge") &&
		(modLoader == "fabric" || modLoader == "quilt") {
		return true
	}
	return false
}

// AttachLoaderCompat позначає Incompatible=true для модів.
func AttachLoaderCompat(mods []model.ModEntry, loader string, connectorPresent bool) {
	buildLoader := strings.ToLower(loader)
	if buildLoader == "" {
		return
	}
	for i := range mods {
		modLoaders := mods[i].Loaders
		if len(modLoaders) == 0 {
			if mods[i].Loader == "" || strings.ToLower(mods[i].Loader) == "unknown" {
				continue
			}
			modLoaders = []string{mods[i].Loader}
		}
		compatible, native := false, false
		for _, ml := range modLoaders {
			ml = strings.ToLower(ml)
			if ml == "" || ml == "unknown" {
				continue
			}
			if LoadersCompatible(buildLoader, ml, false) {
				compatible, native = true, true
				break
			}
			if LoadersCompatible(buildLoader, ml, connectorPresent) {
				compatible = true
			}
		}
		if !compatible {
			mods[i].Incompatible = true
			mods[i].IncompatibleReason = strings.ToLower(mods[i].Loader)
		}
		mods[i].ViaConnector = compatible && !native
	}
}

// IsSinytraConnectorID — modId належить Sinytra Connector (стара і нова назва).
func IsSinytraConnectorID(id string) bool {
	return id == sinytraConnectorModID || id == "connectormod"
}

// HasSinytraConnector перевіряє, чи серед увімкнених модів збірки є Sinytra Connector.
func HasSinytraConnector(mods []model.ModEntry) bool {
	for i := range mods {
		if IsSinytraConnectorID(mods[i].ID) && mods[i].Enabled {
			return true
		}
	}
	return false
}

// MergeLoaders об'єднує два списки лоадерів без дублікатів.
func MergeLoaders(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, l := range a {
		key := strings.ToLower(l)
		if l == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, l)
	}
	for _, l := range b {
		key := strings.ToLower(l)
		if l == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, l)
	}
	return out
}

// DuplicateGroups групує увімкнені моди з однаковим modId.
func DuplicateGroups(mods []model.ModEntry) []model.DuplicateModGroup {
	byID := map[string][]model.ModEntry{}
	for _, m := range mods {
		if m.ID == "" || !m.Enabled {
			continue
		}
		byID[m.ID] = append(byID[m.ID], m)
	}
	var out []model.DuplicateModGroup
	for id, group := range byID {
		if len(group) > 1 {
			out = append(out, model.DuplicateModGroup{Sha1: id, Mods: group})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sha1 < out[j].Sha1 })
	return out
}

// SameVersion порівнює встановлений файл/версію мода з файлом/ версією, знайденою на Modrinth/CurseForge.
func SameVersion(installedFile, installedVersion, remoteFile, remoteVersion string) bool {
	instFile := strings.TrimSuffix(installedFile, ".disabled")
	if instFile != "" && remoteFile != "" && strings.EqualFold(decodeURLTokens(instFile), decodeURLTokens(remoteFile)) {
		return true
	}
	if installedVersion == "" || remoteVersion == "" {
		return false
	}
	return sameReleaseVersion(installedVersion, remoteVersion)
}

// decodeURLTokens розкодовує %XX у назві файлу (наприклад %2B → +).
func decodeURLTokens(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	return pctRunRe.ReplaceAllStringFunc(s, func(run string) string {
		b, err := hex.DecodeString(strings.ReplaceAll(run, "%", ""))
		if err != nil || !utf8.Valid(b) {
			return run
		}
		return string(b)
	})
}

// sameReleaseVersion — чи це той самий реліз, якщо прибрати суфікси лоадера й збірки.
func sameReleaseVersion(a, b string) bool {
	ca := versionCore(a)
	cb := versionCore(b)
	if ca == "" || cb == "" {
		return false
	}
	if ca == cb {
		return true
	}
	return versions.Compare(ca, cb) == 0
}

// versionCore — «ядро» версії для порівняння.
func versionCore(s string) string {
	s = decodeURLTokens(strings.TrimSpace(s))
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	low := strings.ToLower(s)
	for _, suf := range versionLoaderSuffixes {
		if strings.HasSuffix(low, suf) {
			low = low[:len(low)-len(suf)]
			break
		}
	}
	return low
}

// NormalizeDepName зводить назву мода до літер і цифр у нижньому регістрі для порівняння.
func NormalizeDepName(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// CleanSearchName прибирає з назви jar-файлу версійні/складальні суфікси.
func CleanSearchName(name string) string {
	s := name
	for {
		idx := strings.LastIndexByte(s, '-')
		if idx <= 0 {
			break
		}
		seg := s[idx+1:]
		if isSearchNoise(seg) {
			s = s[:idx]
			continue
		}
		break
	}
	if s == "" {
		return name
	}
	return s
}

// isSearchNoise — сегмент назви, який не є частиною «слагу» мода.
func isSearchNoise(seg string) bool {
	if seg == "" {
		return false
	}
	if seg[0] >= '0' && seg[0] <= '9' {
		return true
	}
	switch strings.ToLower(seg) {
	case "all", "universal", "sources", "dev", "src", "stable", "beta", "alpha", "latest",
		"forge", "fabric", "neoforge", "quilt":
		return true
	}
	return false
}

// BestCurseForgeMatch обирає з результатів пошуку CurseForge проєкт, що найкраще збігається з назвою мода.
func BestCurseForgeMatch(hits []custompack.CFSearchHit, name string) *custompack.CFSearchHit {
	if len(hits) == 0 {
		return nil
	}
	needle := NormalizeDepName(name)
	if needle == "" {
		return nil
	}
	for i := range hits {
		if NormalizeDepName(hits[i].Slug) == needle || NormalizeDepName(hits[i].Name) == needle {
			return &hits[i]
		}
	}
	for i := range hits {
		if strings.HasPrefix(NormalizeDepName(hits[i].Slug), needle) || strings.HasPrefix(NormalizeDepName(hits[i].Name), needle) {
			return &hits[i]
		}
	}
	for i := range hits {
		hit := NormalizeDepName(hits[i].Name)
		if hit != "" && (strings.Contains(hit, needle) || strings.Contains(needle, hit)) {
			return &hits[i]
		}
	}
	return nil
}

// StrictCurseForgeMatch — строгий збіг для пошуку без фільтрів версії гри/лоадера.
func StrictCurseForgeMatch(hits []custompack.CFSearchHit, name string) *custompack.CFSearchHit {
	if len(hits) == 0 {
		return nil
	}
	needle := NormalizeDepName(name)
	if needle == "" {
		return nil
	}
	for i := range hits {
		if NormalizeDepName(hits[i].Slug) == needle || NormalizeDepName(hits[i].Name) == needle {
			return &hits[i]
		}
	}
	for i := range hits {
		if strings.HasPrefix(NormalizeDepName(hits[i].Slug), needle) || strings.HasPrefix(NormalizeDepName(hits[i].Name), needle) {
			return &hits[i]
		}
	}
	return nil
}

// MarkCurrentVersion позначає IsCurrent=true на опції(ях), що відповідають фактично встановленому файлу мода.
func MarkCurrentVersion(opts []model.ModVersionOption, mod *model.ModEntry) {
	if mod == nil {
		return
	}
	for i := range opts {
		if mod.Sha1 != "" && opts[i].Sha1 != "" && strings.EqualFold(opts[i].Sha1, mod.Sha1) {
			opts[i].IsCurrent = true
			return
		}
	}
	if mod.FileName != "" {
		wantFile := decodeURLTokens(strings.TrimSuffix(mod.FileName, ".disabled"))
		for i := range opts {
			if opts[i].Filename != "" && strings.EqualFold(decodeURLTokens(opts[i].Filename), wantFile) {
				opts[i].IsCurrent = true
				return
			}
		}
	}
	if mod.Version != "" {
		for i := range opts {
			if opts[i].VersionNumber != "" && sameReleaseVersion(opts[i].VersionNumber, mod.Version) {
				opts[i].IsCurrent = true
				return
			}
		}
	}
}

// curseForgeTypePath повертає шлях CurseForge для типу контенту.
func curseForgeTypePath(projectType string) string {
	switch projectType {
	case "resourcepack":
		return "texture-packs"
	case "shader":
		return "shader-packs"
	case "datapack":
		return "data-packs"
	default:
		return "mc-mods"
	}
}

// PageURL будує URL сторінки мода за джерелом/slug/projectId.
func PageURL(source, slug, projectID string) string {
	return PageURLWithType(source, slug, projectID, "mod")
}

// PageURLWithType будує URL сторінки контенту з урахуванням типу.
func PageURLWithType(source, slug, projectID, projectType string) string {
	switch source {
	case "modrinth":
		if slug != "" {
			return "https://modrinth.com/mod/" + slug
		}
		if projectID != "" {
			return "https://modrinth.com/mod/" + projectID
		}
	case "curseforge":
		path := curseForgeTypePath(projectType)
		if slug != "" {
			return "https://www.curseforge.com/minecraft/" + path + "/" + slug
		}
		if projectID != "" {
			return "https://www.curseforge.com/minecraft/" + path + "/" + projectID
		}
	}
	return ""
}

// StripIcons виносить іконки зі списку: IconData -> HasIcon.
func StripIcons(mods []model.ModEntry) {
	for i := range mods {
		if mods[i].IconData != "" {
			mods[i].HasIcon = true
			mods[i].IconData = ""
		}
	}
}

// LeanCopy — «худа» копія списку модів для modUpdateCache: лише поля, які кеш реально віддає назад.
func LeanCopy(mods []model.ModEntry) []model.ModEntry {
	out := make([]model.ModEntry, len(mods))
	for i := range mods {
		out[i] = model.ModEntry{
			FileName:      mods[i].FileName,
			HasUpdate:     mods[i].HasUpdate,
			LatestVersion: mods[i].LatestVersion,
			LatestURL:     mods[i].LatestURL,
			Source:        mods[i].Source,
			ProjectID:     mods[i].ProjectID,
			ProjectSlug:   mods[i].ProjectSlug,
			IconURL:       mods[i].IconURL,
			// Назва/автор/версія — щоб заповнене з Modrinth не губилось при повторному показі з кешу.
			Name:    mods[i].Name,
			Author:  mods[i].Author,
			Version: mods[i].Version,
		}
	}
	return out
}

// sinytraConnectorModID — modId Sinytra Connector (запускає Fabric-моди на Forge/NeoForge).
const sinytraConnectorModID = "connector"

var pctRunRe = regexp.MustCompile(`(?:%[0-9A-Fa-f]{2})+`)

// versionLoaderSuffixes — текстові суфікси, які автори додають до номера версії, щоб позначити лоадер.
var versionLoaderSuffixes = []string{"-neoforge", "-forge", "-fabric", "-quilt", "-fml", "-legacyfabric"}

// SameProject — чи це той самий мод: повна назва однакова, а автор із каталогу є серед авторів із файлу.
func SameProject(name, authors, catalogName, catalogAuthor string) bool {
	title, by := NormalizeDepName(name), NormalizeDepName(catalogAuthor)
	return len(title) > 2 && title == NormalizeDepName(catalogName) &&
		len(by) > 2 && strings.Contains(NormalizeDepName(authors), by)
}
