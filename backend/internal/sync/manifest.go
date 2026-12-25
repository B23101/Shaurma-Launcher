// Пакет sync реалізує синхронізацію збірок Шаурма.
package sync

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"shaurma-launcher-backend/internal/creds"
	"shaurma-launcher-backend/internal/imagemime"
	"shaurma-launcher-backend/internal/packrules"
	"strings"
	"time"
)

// PacksIndex — packs-index.json, легкий корінний файл (розділ 2.1 V2).
type PacksIndex struct {
	Version     int              `json:"version"`
	GeneratedAt string           `json:"generatedAt"`
	Packs       []PacksIndexPack `json:"packs"`
}

type PacksIndexPack struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	MCVersion          string   `json:"mcVersion"`
	Loader             string   `json:"loader"`
	LoaderVersion      string   `json:"loaderVersion"`
	IconPath           string   `json:"iconPath,omitempty"`
	IconEtag           string   `json:"iconEtag,omitempty"`
	BackgroundPath     string   `json:"backgroundPath,omitempty"`
	BackgroundEtag     string   `json:"backgroundEtag,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	AccentColor        string   `json:"accentColor,omitempty"`
	ServerIP           string   `json:"serverIp,omitempty"`
	OfficialServerSync bool     `json:"officialServerSync,omitempty"`
	ManifestPath       string   `json:"manifestPath"`
	ManifestEtag       string   `json:"manifestEtag,omitempty"`
	UpdatedAt          string   `json:"updatedAt"`
	LaunchArgs         []string `json:"launchArgs,omitempty"`
	RecommendedRAMMB   int      `json:"recommendedRamMb,omitempty"`
	FolderID           string   `json:"folderId,omitempty"`
	FolderName         string   `json:"folderName,omitempty"`
	FolderColor        string   `json:"folderColor,omitempty"`
	FolderOrder        int      `json:"folderOrder,omitempty"`
	FolderPosition     int      `json:"folderPosition,omitempty"`
}

// PackManifest — packs/<id>/manifest.json, повний маніфест однієї збірки (розділ 2.2 V2).
type PackManifest struct {
	ID                 string            `json:"id"`
	SchemaVersion      int               `json:"schemaVersion"`
	MCVersion          string            `json:"mcVersion"`
	Loader             string            `json:"loader"`
	LoaderVersion      string            `json:"loaderVersion"`
	UpdatedAt          string            `json:"updatedAt"`
	ContentHash        string            `json:"contentHash"`
	HashMods           []HashMod         `json:"hashMods"`
	WorkerFiles        []WorkerFile      `json:"workerFiles"`
	OnMissingFiles     []OnMissingFile   `json:"onMissingFiles"`
	OnMissingFolders   []OnMissingFolder `json:"onMissingFolders,omitempty"`
	ServerIP           string            `json:"serverIp,omitempty"`
	OfficialServerSync bool              `json:"officialServerSync,omitempty"`
	AccentColor        string            `json:"accentColor,omitempty"`
	LaunchArgs         []string          `json:"launchArgs,omitempty"`
	RecommendedRAMMB   int               `json:"recommendedRamMb,omitempty"`
	// SettingsRules — правила налаштувань гравців (options.txt, параметри конфігів, чистка тек).
	SettingsRules *packrules.Rules `json:"settingsRules,omitempty"`
}

// HashMod — мод, який завантажується з каталогу (Modrinth/CurseForge) за хешем.
type HashMod struct {
	FileName    string `json:"fileName"`
	DestPath    string `json:"destPath,omitempty"`
	SHA1        string `json:"sha1,omitempty"`
	SHA512      string `json:"sha512,omitempty"`
	FileSize    int64  `json:"fileSize"`
	DownloadURL string `json:"downloadUrl"`
	UpdatedAt   string `json:"updatedAt"`
	Keep        string `json:"keep,omitempty"` // KeepMissing | KeepFirst; порожньо — завжди як у збірці
}

// Правила для окремих файлів поза mods/.
const (
	KeepMissing = "missing" // поставити, якщо файлу немає; наявний не чіпати
	KeepFirst   = "first"   // поставити один раз за все життя збірки
)

// needed — чи треба завантажити файл.
func (hm HashMod) needed(rec FileRecord, has, exists bool) bool {
	switch hm.Keep {
	case KeepMissing:
		return !exists
	case KeepFirst:
		return !has && !exists
	}
	return !has || !exists || isNewer(hm.UpdatedAt, rec.UpdatedAt)
}

// FullRoots — теки, які збірка віддає лише окремими файлами і повністю знає їхній вміст.
func (m *PackManifest) FullRoots() []string {
	open := map[string]bool{}
	for _, o := range m.OnMissingFolders {
		open[strings.ToLower(strings.Trim(o.LocalPath, "/"))] = true
	}
	seen := map[string]bool{}
	var roots []string
	for _, hm := range m.HashMods {
		top, _, deeper := strings.Cut(hm.DestPath, "/")
		if deeper && hm.Keep == "" && !open[strings.ToLower(top)] && !seen[top] {
			seen[top] = true
			roots = append(roots, top)
		}
	}
	return roots
}

// ListedPaths — шляхи файлів поза mods/, які збірка качає окремо (малими літерами).
func (m *PackManifest) ListedPaths() map[string]bool {
	out := map[string]bool{}
	for _, hm := range m.HashMods {
		if hm.DestPath != "" {
			out[strings.ToLower(hm.DestPath)] = true
		}
	}
	return out
}

// WorkerFileKind — тип файлу, що якається з Worker (Черга B).
type WorkerFileKind string

const (
	KindBundledMod     WorkerFileKind = "bundled-mod"
	KindOverrideFile   WorkerFileKind = "override-file"
	KindOverrideFolder WorkerFileKind = "override-folder"
)

// WorkerFile — bundled-мод / override-файл / override-архів (Черга B).
type WorkerFile struct {
	Kind        WorkerFileKind `json:"kind"`
	FileName    string         `json:"fileName,omitempty"`
	LocalPath   string         `json:"localPath,omitempty"`
	Path        string         `json:"path"`
	SHA256      string         `json:"sha256"`
	FileSize    int64          `json:"fileSize"`
	ArchiveSize int64          `json:"archiveSize,omitempty"`
	FileCount   int            `json:"fileCount,omitempty"`
	UpdatedAt   string         `json:"updatedAt"`
}

// DestPath повертає відносний (до кореня установки збірки) шлях, куди файл має бути записаний на диску гравця.
func (w WorkerFile) DestPath() string {
	switch w.Kind {
	case KindBundledMod:
		return "mods/" + w.FileName
	case KindOverrideFile:
		return w.LocalPath
	case KindOverrideFolder:
		return w.LocalPath
	default:
		return w.LocalPath
	}
}

// OnMissingFile — файл, що довстановлюється лише якщо гравець його видалив.
type OnMissingFile struct {
	LocalPath string `json:"localPath"`
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	First     bool   `json:"first,omitempty"` // лише раз: видалене гравцем не повертається
}

// OnMissingFolder — тека (наприклад "config/"), позначена правилом on_missing / first_install_only.
type OnMissingFolder struct {
	LocalPath string `json:"localPath"`
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	FileSize  int64  `json:"fileSize"`
	FileCount int    `json:"fileCount"`
	First     bool   `json:"first,omitempty"` // лише раз: ані нове не додається, ані видалене не повертається
}

// Точна копія форми pack-manager/internal/model.Whitelist.
type Whitelist struct {
	Version   int              `json:"version"`
	UpdatedAt string           `json:"updatedAt"`
	Entries   []WhitelistEntry `json:"entries"`
}

type WhitelistEntry struct {
	ModID      string `json:"modId"`
	Name       string `json:"name,omitempty"`
	Source     string `json:"source,omitempty"`
	SourceRef  string `json:"sourceRef,omitempty"`
	Platform   string `json:"platform,omitempty"`
	ProjectID  string `json:"projectId,omitempty"`
	IconURL    string `json:"iconUrl,omitempty"`
	ProjectURL string `json:"projectUrl,omitempty"`
	AddedAt    string `json:"addedAt,omitempty"`
}

// AccountCred — одна ідентичність для worker'а (worker/acl.js: resolveIdentities).
type AccountCred struct {
	Token string
	Nick  string
}

// AuthHeaderProvider повертає поточний список акаунтів користувача.
type AuthHeaderProvider func() []AccountCred

// ManifestClient якає packs-index.json і per-pack manifest.json з Worker.
type ManifestClient struct {
	BaseURL string
	Token   string
	Client  *http.Client

	Accounts AuthHeaderProvider
}

func NewManifestClient(baseURL, token string) *ManifestClient {
	return &ManifestClient{
		BaseURL: baseURL,
		Token:   token,
		Client: clientWithSafeRedirects(&http.Client{
			Timeout: 20 * time.Second,
		}),
	}
}

// SetAccountsProvider підключає джерело акаунтів користувача.
func (c *ManifestClient) SetAccountsProvider(p AuthHeaderProvider) {
	c.Accounts = p
}

func (c *ManifestClient) newRequest(path string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	creds.Apply(req.Header, c.Token)
	c.applyIdentityHeaders(req)
	return req, nil
}

// applyIdentityHeaders додає X-Shaurma-Auth.
func (c *ManifestClient) applyIdentityHeaders(req *http.Request) {
	if c.Accounts == nil {
		return
	}
	creds := c.Accounts()
	if len(creds) == 0 {
		return
	}
	type authEntry struct {
		Token string `json:"token,omitempty"`
		Nick  string `json:"nick,omitempty"`
	}
	entries := make([]authEntry, 0, len(creds))
	for _, cr := range creds {
		if cr.Token != "" {
			entries = append(entries, authEntry{Token: cr.Token})
		} else if cr.Nick != "" {
			entries = append(entries, authEntry{Nick: cr.Nick})
		}
	}
	if len(entries) == 0 {
		return
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return
	}
	req.Header.Set("X-Shaurma-Auth", string(data))
}

// FetchPacksIndex якає легкий кореневий packs-index.json.
func (c *ManifestClient) FetchPacksIndex() (*PacksIndex, error) {
	req, err := c.newRequest("/packs-index.json")
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, classifyNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("packs-index.json: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var idx PacksIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parse packs-index.json: %w", err)
	}
	return &idx, nil
}

// FetchPackManifest якає повний manifest.json однієї збірки за шляхом з packs-index.json (entry.ManifestPath).
func (c *ManifestClient) FetchPackManifest(manifestPath string) (*PackManifest, error) {
	if manifestPath == "" {
		return nil, fmt.Errorf("порожній manifestPath")
	}
	req, err := c.newRequest("/" + manifestPath)
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, classifyNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", manifestPath, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var pm PackManifest
	if err := json.Unmarshal(data, &pm); err != nil {
		return nil, fmt.Errorf("parse %s: %w", manifestPath, err)
	}
	return &pm, nil
}

// CheckHealth перевіряє /health — легкий ендпоінт без токена.
func (c *ManifestClient) CheckHealth() error {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return classifyNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("worker health: HTTP %d", resp.StatusCode)
	}
	return nil
}

// FetchAsset якає асет збірки (іконка/фон) з Worker і повертає тіло файлу та Content-Type.
func (c *ManifestClient) FetchAsset(path string) ([]byte, string, error) {
	if path == "" {
		return nil, "", fmt.Errorf("порожній шлях асета")
	}
	req, err := c.newRequest("/" + strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, "", err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, "", classifyNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("asset %s: HTTP %d", path, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "image/") {
		ct = imagemime.ByExt(path, "application/octet-stream")
	}
	return data, ct, nil
}

// FetchWhitelist якає один білий список за шляхом.
func (c *ManifestClient) FetchWhitelist(path string) (*Whitelist, error) {
	req, err := c.newRequest("/" + strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, classifyNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return &Whitelist{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var wl Whitelist
	if err := json.Unmarshal(data, &wl); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &wl, nil
}

// Дзеркало model.WikiDoc з Pack Manager.
type PackWikiSection struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Icon   string `json:"icon,omitempty"`
	Image  string `json:"image,omitempty"`
	Body   string `json:"body,omitempty"`
	Format string `json:"format,omitempty"`
}

type PackWikiDoc struct {
	Enabled     bool              `json:"enabled"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	UpdatedAt   string            `json:"updatedAt,omitempty"`
	Sections    []PackWikiSection `json:"sections"`
}

// FetchPackWiki якає packs/<id>/wiki.json.
func (c *ManifestClient) FetchPackWiki(packID string) (*PackWikiDoc, error) {
	path := "packs/" + packID + "/wiki.json"
	req, err := c.newRequest("/" + path)
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, classifyNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var doc PackWikiDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &doc, nil
}
