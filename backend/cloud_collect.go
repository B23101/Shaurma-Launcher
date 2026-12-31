package main

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/share"
)

// Що потрапляє в хмарну копію: файли за вибором гравця плюс службові записи @look і @settings.

const (
	itemLook     = "@look.json"
	itemIcon     = "@icon"
	itemBanner   = "@banner"
	itemSettings = "@settings.json"
	itemGame     = "@game.json"
	secretMarker = "__shaurma_secret__"
	maxImage     = 8 << 20
)

// metaNames — усі службові записи копії.
var metaNames = []string{itemLook, itemIcon, itemBanner, itemSettings, itemGame}

var packCloudDefaults = []string{"mods", "config", "defaultconfigs", "kubejs", "resourcepacks", "shaderpacks",
	"datapacks", "options.txt", "servers.dat"}

var serverCloudDefaults = []string{"mods", "plugins", "config", "datapacks", "defaultconfigs", "kubejs",
	"server.properties", "ops.json", "whitelist.json", "banned-players.json", "banned-ips.json", "eula.txt",
	"velocity.toml", "bukkit.yml", "spigot.yml"}

// Те, що на сервері ніколи не покидає пристрій: секрети, кеші, те, що ядро завантажить саме.
var serverCloudNever = []string{".shaurma", "logs", "crash-reports", "cache", "libraries", "versions", "bundler",
	".fabric", ".quilt", "backups", "forwarding.secret", ".console_history", "usercache.json"}

var packCloudNever = []string{"screenshots", "backups", "usercache.json", "usernamecache.json"}

func hasPathPrefix(rel string, list []string) bool {
	rel = strings.ToLower(rel)
	for _, p := range list {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

func cloudHidden(kind, rel string) bool {
	base := strings.ToLower(filepath.Base(rel))
	if base == "session.lock" || strings.HasSuffix(base, ".tmp") || strings.HasSuffix(base, ".part") {
		return true
	}
	if share.ValidateRelPath(rel) != nil {
		return true
	}
	if kind == worldKindServer {
		return hasPathPrefix(rel, serverCloudNever)
	}
	return export.IsNeverExportable(rel) || hasPathPrefix(rel, packCloudNever)
}

// cloudRoot — тека, яку копіюють.
func (a *App) cloudRoot(kind, id string) (string, error) {
	if kind == worldKindServer {
		srv, err := a.srvAPI.Store().Get(id)
		if err != nil {
			return "", err
		}
		return srv.Dir, nil
	}
	build, err := a.resolveLaunchBuild(id)
	if err != nil {
		return "", err
	}
	if build.IsShaurma {
		return "", errors.New("офіційні збірки Шаурма вже оновлюються самі, копія для них не потрібна")
	}
	return a.gameDir(id), nil
}

// CloudScanFolder — один рівень дерева вікна вибору.
func (a *App) CloudScanFolder(kind, id, folder string) ([]export.ExportCandidate, error) {
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return nil, err
	}
	dir := folder
	if dir == "" {
		dir = "."
	}
	if !fs.ValidPath(dir) {
		return nil, fs.ErrInvalid
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	entries, err := fs.ReadDir(r.FS(), dir)
	if err != nil {
		return nil, err
	}
	defaults := packCloudDefaults
	if kind == worldKindServer {
		defaults = serverCloudDefaults
	}
	out := []export.ExportCandidate{}
	files := []export.ExportCandidate{}
	for _, e := range entries {
		rel := e.Name()
		if dir != "." {
			rel = folder + "/" + rel
		}
		if cloudHidden(kind, rel) || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		c := export.ExportCandidate{Path: rel, Type: "directory", DefaultSelected: hasPathPrefix(rel, defaults) ||
			(kind == worldKindServer && dir == "." && strings.HasSuffix(strings.ToLower(rel), ".jar"))}
		if e.IsDir() {
			out = append(out, c)
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		c.Type, c.Size, c.Modified = "file", info.Size(), info.ModTime().Unix()
		files = append(files, c)
	}
	return append(out, files...), nil
}

// walkSelection проходить теку, заходячи лише туди, де щось вибрано.
func walkSelection(ctx context.Context, kind, root string, sel cloud.Selection, visit func(rel, abs string, info fs.FileInfo) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			inside := slices.ContainsFunc(sel.Included, func(p string) bool { return strings.HasPrefix(p, rel+"/") })
			if cloudHidden(kind, rel) || (!sel.Has(rel) && !inside) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || cloudHidden(kind, rel) || !sel.Has(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return visit(rel, path, info)
	})
}

// collectItems — локальні файли копії з хешами. known — кеш хешів за розміром і часом зміни.
func (a *App) collectItems(ctx context.Context, kind, id string, link *cloudLink) ([]cloud.Item, error) {
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return nil, err
	}
	if len(link.Selection.Included) == 0 {
		return a.metaItems(kind, id, link)
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return nil, errors.New("теку збірки не знайдено: " + root)
	}
	var items []cloud.Item
	cache := loadCloudHashes(root)
	mods := map[int]int64{} // індекс у items -> час зміни прочитаного з Диска ПК файлу
	err = walkSelection(ctx, kind, root, link.Selection, func(rel, abs string, info fs.FileInfo) error {
		if data, ok, err := secretFree(kind, rel, abs); ok || err != nil {
			if err != nil {
				return err
			}
			items = append(items, cloud.Item{Path: rel, Data: data})
			return nil
		}
		it := cloud.Item{Path: rel, Abs: abs, Size: info.Size()}
		mod := info.ModTime().UnixNano()
		if k, ok := link.Files[rel]; ok && k.Size == info.Size() && k.Mod == mod {
			it.Hash = k.Hash
		} else {
			it.Hash = cache.get(rel, info.Size(), mod)
		}
		mods[len(items)] = mod
		items = append(items, it)
		return nil
	})
	if err != nil {
		return nil, err
	}
	meta, err := a.metaItems(kind, id, link)
	if err != nil {
		return nil, err
	}
	items = append(items, meta...)
	err = cloud.Hash(ctx, items)
	// Пораховане зберігається й тоді, коли перевірку перервали.
	for i, mod := range mods {
		if it := items[i]; it.Hash != "" {
			cache.put(it.Path, it.Size, mod, it.Hash)
		}
	}
	cache.save()
	return items, err
}

var reYAMLSecret = regexp.MustCompile(`(?m)^(\s*(?:secret|forwarding-secret)\s*[:=]\s*)[^\r\n]+`)

func isSecretProp(key string) bool {
	k := strings.ToLower(key)
	return servers.PropertiesSchema[key].Secret || strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "token")
}

// secretFree — вміст конфігів сервера без паролів і секретів.
func secretFree(kind, rel, abs string) ([]byte, bool, error) {
	if kind != worldKindServer {
		return nil, false, nil
	}
	props := rel == "server.properties"
	if !props && rel != "config/paper-global.yml" && rel != "velocity.toml" && rel != "paper.yml" {
		return nil, false, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, false, err
	}
	if !props {
		return reYAMLSecret.ReplaceAll(data, []byte("${1}"+secretMarker)), true, nil
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		key, value, ok := strings.Cut(strings.TrimRight(line, "\r"), "=")
		if ok && !strings.HasPrefix(key, "#") && value != "" && isSecretProp(strings.TrimSpace(key)) {
			lines[i] = key + "=" + secretMarker
		}
	}
	return []byte(strings.Join(lines, "\n")), true, nil
}

// restoreSecrets повертає локальні секрети на місце маркерів; нового пароля RCON не лишає порожнім.
func restoreSecrets(rel string, incoming, local []byte) []byte {
	if !strings.Contains(string(incoming), secretMarker) {
		return incoming
	}
	if rel != "server.properties" {
		old := reYAMLSecret.FindAll(local, -1)
		i := 0
		return reYAMLSecret.ReplaceAllFunc(incoming, func(line []byte) []byte {
			if i < len(old) {
				i++
				return old[i-1]
			}
			return []byte(strings.Replace(string(line), secretMarker, "", 1))
		})
	}
	have := map[string]string{}
	for _, line := range strings.Split(string(local), "\n") {
		if k, v, ok := strings.Cut(strings.TrimRight(line, "\r"), "="); ok {
			have[k] = v
		}
	}
	lines := strings.Split(string(incoming), "\n")
	for i, line := range lines {
		k, v, ok := strings.Cut(strings.TrimRight(line, "\r"), "=")
		if !ok || v != secretMarker {
			continue
		}
		value := have[k]
		if value == "" && k == "rcon.password" {
			b := make([]byte, 12)
			_, _ = rand.Read(b)
			value = hex.EncodeToString(b)
		}
		lines[i] = k + "=" + value
	}
	return []byte(strings.Join(lines, "\n"))
}

type cloudLook struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`
	Icon        string `json:"icon,omitempty"`
	IconExt     string `json:"iconExt,omitempty"`
	BannerExt   string `json:"bannerExt,omitempty"`
}

// cloudGame — версія гри та лоадер. Відправляється завжди: моди нової версії без неї не запустяться.
type cloudGame struct {
	MC            string `json:"mc"`
	Loader        string `json:"loader,omitempty"`
	LoaderVersion string `json:"loaderVersion,omitempty"`
}

type cloudSettings struct {
	UseCustomRAM bool   `json:"useCustomRam,omitempty"`
	MinRAMMB     int    `json:"minRamMb,omitempty"`
	MaxRAMMB     int    `json:"maxRamMb,omitempty"`
	MaxRAM       int    `json:"maxRamOverride,omitempty"`
	MinRAM       int    `json:"minRamOverride,omitempty"`
	JavaArgs     string `json:"javaArgs,omitempty"`
	Fullscreen   *bool  `json:"fullscreen,omitempty"`
	Width        int    `json:"windowWidth,omitempty"`
	Height       int    `json:"windowHeight,omitempty"`
	// сервер
	RAMMB int `json:"ramMb,omitempty"`
}

func imageFile(path string) ([]byte, string) {
	st, err := os.Stat(path)
	if path == "" || err != nil || st.Size() > maxImage {
		return nil, ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ""
	}
	ext := strings.ToLower(filepath.Ext(path))
	if !slices.Contains([]string{".png", ".jpg", ".jpeg", ".webp", ".gif"}, ext) {
		ext = ".png"
	}
	return data, ext
}

// metaItems — вигляд і налаштування збірки. Java і тека збірки в копію не йдуть: вони свої на кожному ПК.
func (a *App) metaItems(kind, id string, link *cloudLink) ([]cloud.Item, error) {
	var items []cloud.Item
	add := func(path string, v any) {
		data, _ := json.Marshal(v)
		items = append(items, cloud.Item{Path: path, Data: data})
	}
	if kind == worldKindServer {
		srv, err := a.srvAPI.Store().Get(id)
		if err != nil {
			return nil, err
		}
		if link.Look {
			add(itemLook, cloudLook{Name: link.nameInCloud(srv.Name)})
		}
		if link.Settings {
			add(itemSettings, cloudSettings{RAMMB: srv.RAMMB})
		}
		add(itemGame, cloudGame{srv.MCVersion, string(srv.Core), srv.LoaderVer})
		return items, cloud.Hash(context.Background(), items)
	}
	pack, ok := a.customPacks.Get(id)
	if !ok {
		return nil, errors.New("збірку не знайдено")
	}
	add(itemGame, cloudGame{pack.MCVersion, string(pack.Loader), pack.LoaderVersion})
	if link.Look {
		look := cloudLook{Name: link.nameInCloud(pack.Name), Description: pack.Description, Color: pack.Color, Icon: pack.Icon}
		abs := func(p string) string {
			if p == "" || filepath.IsAbs(p) {
				return p
			}
			return filepath.Join(a.packDir(id, ""), p)
		}
		if data, ext := imageFile(abs(pack.IconPath)); data != nil {
			look.IconExt = ext
			items = append(items, cloud.Item{Path: itemIcon, Data: data})
		}
		if data, ext := imageFile(abs(pack.BackgroundPath)); data != nil {
			look.BannerExt = ext
			items = append(items, cloud.Item{Path: itemBanner, Data: data})
		}
		add(itemLook, look)
	}
	if link.Settings {
		// Успадковане від основи записується значеннями: копія повна й без неї.
		ram := &launchBuild{UseCustomRAM: pack.UseCustomRAM, MinRAMMB: pack.MinRAMMB, MaxRAMMB: pack.MaxRAMMB}
		c := a.launchConfig(id, ram)
		add(itemSettings, cloudSettings{UseCustomRAM: ram.UseCustomRAM, MinRAMMB: ram.MinRAMMB, MaxRAMMB: ram.MaxRAMMB,
			MaxRAM: c.MaxRAMOverride, MinRAM: c.MinRAMOverride, JavaArgs: c.JavaArgsOverride, Fullscreen: c.FullscreenOverride,
			Width: c.WindowWidthOverride, Height: c.WindowHeightOverride})
	}
	return items, cloud.Hash(context.Background(), items)
}

// nameInCloud — назва для копії: «X (2)», що з'явилась лише тому, що «X» тут уже є, у хмару не йде.
func (l *cloudLink) nameInCloud(local string) string {
	if l.CloudName != "" && local == l.LocalName {
		return l.CloudName
	}
	return local
}

// nameHere — під якою назвою збірка з копії житиме на цьому ПК.
func (a *App) nameHere(kind, id, cloudName string) string {
	if link, err := a.loadLink(kind, id); err == nil && link != nil && link.CloudName == cloudName && link.LocalName != "" {
		return link.LocalName
	}
	return a.freeName(kind, id, cloudName)
}

// applyMeta застосовує вигляд і налаштування з копії.
func (a *App) applyMeta(kind, id string, files map[string][]byte) error {
	var look *cloudLook
	var set *cloudSettings
	var game *cloudGame
	if data := files[itemGame]; data != nil {
		if err := json.Unmarshal(data, &game); err != nil {
			return err
		}
	}
	if data := files[itemLook]; data != nil {
		if err := json.Unmarshal(data, &look); err != nil {
			return err
		}
	}
	if data := files[itemSettings]; data != nil {
		if err := json.Unmarshal(data, &set); err != nil {
			return err
		}
	}
	if look != nil && look.Name != "" {
		look.Name = a.nameHere(kind, id, look.Name)
	}
	if kind == worldKindServer {
		srv, err := a.srvAPI.Store().Get(id)
		if err != nil {
			return err
		}
		if look != nil && look.Name != "" {
			srv.Name = look.Name
		}
		if set != nil && set.RAMMB > 0 {
			srv.RAMMB = set.RAMMB
		}
		if game != nil && game.MC != "" && game.Loader != "" {
			srv.MCVersion, srv.Core, srv.LoaderVer = game.MC, game.Loader, game.LoaderVersion
		}
		return a.srvAPI.Store().Save(srv)
	}
	pack, ok := a.customPacks.Get(id)
	if !ok {
		return errors.New("збірку не знайдено")
	}
	// Картинка з хмари: лише відомі розширення, ім'я — наше.
	save := func(item, name, ext string) (string, error) {
		data := files[item]
		if data == nil || !slices.Contains([]string{".png", ".jpg", ".jpeg", ".webp", ".gif"}, ext) {
			return "", nil
		}
		path := filepath.Join(a.packDir(id, ""), name+"-cloud"+ext)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return "", err
		}
		return path, nil
	}
	params := CustomPackFormParams{Name: pack.Name, Description: pack.Description, Color: pack.Color, Icon: pack.Icon,
		MCVersion: pack.MCVersion, Loader: string(pack.Loader), LoaderVersion: pack.LoaderVersion,
		UseCustomRAM: pack.UseCustomRAM, MinRAMMB: pack.MinRAMMB, MaxRAMMB: pack.MaxRAMMB,
		UseSeparateJava: pack.UseSeparateJava, JavaPath: pack.JavaPath}
	changed := false
	if game != nil && game.MC != "" && *game != (cloudGame{pack.MCVersion, string(pack.Loader), pack.LoaderVersion}) {
		params.MCVersion, params.Loader, params.LoaderVersion = game.MC, game.Loader, game.LoaderVersion
		changed = true
	}
	if look != nil {
		params.Name, params.Description, params.Color = look.Name, look.Description, look.Color
		params.Icon, params.IconChanged = look.Icon, look.Icon != pack.Icon
		var err error
		if params.IconSrcPath, err = save(itemIcon, "icon", look.IconExt); err != nil {
			return err
		}
		if params.BackgroundSrcPath, err = save(itemBanner, "banner", look.BannerExt); err != nil {
			return err
		}
		changed = true
	}
	if set != nil {
		params.UseCustomRAM, params.MinRAMMB, params.MaxRAMMB = set.UseCustomRAM, set.MinRAMMB, set.MaxRAMMB
		c := a.cfg.GetInstanceConfig(id)
		c.MaxRAMOverride, c.MinRAMOverride, c.JavaArgsOverride = set.MaxRAM, set.MinRAM, set.JavaArgs
		c.FullscreenOverride, c.WindowWidthOverride, c.WindowHeightOverride = set.Fullscreen, set.Width, set.Height
		if err := a.cfg.SaveInstanceConfig(c); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	_, err := a.UpdateCustomPack(id, params)
	return err
}

// resolveSources замінює моди й паки, які є на Modrinth або CurseForge, посиланнями: у хмару вони не йдуть.
func (a *App) resolveSources(ctx context.Context, items []cloud.Item) {
	type cand struct {
		i    int
		sha1 string
	}
	var list []cand
	for i, it := range items {
		ext := strings.ToLower(filepath.Ext(it.Path))
		top, _, _ := strings.Cut(it.Path, "/")
		if it.Abs == "" || (ext != ".jar" && ext != ".zip") || !slices.Contains([]string{"mods", "plugins", "resourcepacks", "shaderpacks"}, top) {
			continue
		}
		f, err := os.Open(it.Abs)
		if err != nil {
			continue
		}
		h := sha1.New()
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err == nil {
			list = append(list, cand{i, hex.EncodeToString(h.Sum(nil))})
		}
	}
	if len(list) == 0 || ctx.Err() != nil {
		return
	}
	m := &share.Manifest{}
	sha1s := map[string]string{}
	for _, c := range list {
		it := items[c.i]
		m.Files = append(m.Files, share.FileEntry{Path: it.Path, Size: it.Size, SHA256: it.Hash})
		sha1s[it.Path] = c.sha1
	}
	// Modrinth перший: його посилання стабільні й прямі.
	a.shareResolveModrinth(ctx, m, sha1s)
	found := map[string]*share.FileSource{}
	for _, f := range m.Files {
		if f.Src != nil {
			found[f.Path] = f.Src
		}
	}
	for _, c := range list {
		if s := found[items[c.i].Path]; s != nil {
			items[c.i].Src = &cloud.Source{Modrinth: s.Modrinth, Version: s.Version, URL: s.URL}
		}
	}
}

func imageDataURL(data []byte, ext string) string {
	mime := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif"}[ext]
	if mime == "" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}
