// Package newsbanner завантажує й кешує банери релізу та снапшота Minecraft.
package newsbanner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/imagemime"
	"strings"
	"sync"
	"time"
)

const (
	newsBannerManifestURL = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"
	newsBannerNewsURL     = "https://launchercontent.mojang.com/news.json"
	newsBannerContentBase = "https://launchercontent.mojang.com"
	newsBannerTimelineURL = "https://www.minecraft.net/en-us/updates/minecraft-updates-timeline-and-evolution"
	newsBannerSiteBase    = "https://www.minecraft.net"
	newsBannerBrowserUA   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
	newsBannerDirName     = "banners"
	newsBannerTTL         = 4 * time.Hour
	newsBannerMaxBytes    = 25 << 20
	newsBannerHTTPTimeout = 20 * time.Second
)

// newsBannerManifest — частина version_manifest_v2.json, потрібна банерам.
type newsBannerManifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"versions"`
}

// newsEntryImage — обгортка поля playPageImage (нас цікавить лише url).
type newsEntryImage struct {
	URL string `json:"url"`
}

// newsEntry — один запис масиву entries з news.json.
type newsEntry struct {
	Title         string          `json:"title"`
	PlayPageImage *newsEntryImage `json:"playPageImage"`
	NewsPageImage *newsEntryImage `json:"newsPageImage"`
}

// imageURL повертає першу непорожню картинку запису.
func (e *newsEntry) imageURL() string {
	if e == nil {
		return ""
	}
	if e.PlayPageImage != nil && strings.TrimSpace(e.PlayPageImage.URL) != "" {
		return e.PlayPageImage.URL
	}
	if e.NewsPageImage != nil && strings.TrimSpace(e.NewsPageImage.URL) != "" {
		return e.NewsPageImage.URL
	}
	return ""
}

// newsFeed — верхньорівнева структура news.json.
type newsFeed struct {
	Entries []newsEntry `json:"entries"`
}

// newsBannerGet виконує GET із User-Agent.
func newsBannerGet(url string) ([]byte, error) {
	return newsBannerGetUA(url, "shaurma-team/shaurma-launcher/2.0 (news-banner)")
}

// newsBannerGetUA — те саме, але з довільним User-Agent.
func newsBannerGetUA(url, userAgent string) ([]byte, error) {
	client := &http.Client{Timeout: newsBannerHTTPTimeout}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d від %s", resp.StatusCode, url)
	}
	return io.ReadAll(io.LimitReader(resp.Body, newsBannerMaxBytes))
}

// fetchLatestRelease повертає latest.release з Mojang-маніфесту.
func fetchLatestRelease() (string, error) {
	data, err := newsBannerGet(newsBannerManifestURL)
	if err != nil {
		return "", err
	}
	var m newsBannerManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return "", err
	}
	if strings.TrimSpace(m.Latest.Release) == "" {
		return "", fmt.Errorf("у Mojang-маніфесті порожній latest.release")
	}
	return m.Latest.Release, nil
}

// findNewsForVersion шукає в news.json новину.
func findNewsForVersion(feed *newsFeed, version string) *newsEntry {
	if feed == nil || version == "" {
		return nil
	}
	for i := range feed.Entries {
		if newsTitleMentions(feed.Entries[i].Title, version) && feed.Entries[i].imageURL() != "" {
			return &feed.Entries[i]
		}
	}
	return nil
}

// newsTitleMentions — чи згадується номер версії в заголовку новини.
func newsTitleMentions(title, version string) bool {
	if title == "" || version == "" {
		return false
	}
	idx := 0
	for {
		pos := strings.Index(title[idx:], version)
		if pos < 0 {
			return false
		}
		pos += idx
		before := byte(' ')
		if pos > 0 {
			before = title[pos-1]
		}
		after := byte(' ')
		if pos+len(version) < len(title) {
			after = title[pos+len(version)]
		}
		if !isVersionNeighborByte(before) && !isVersionNeighborByte(after) {
			return true
		}
		idx = pos + 1
		if idx >= len(title) {
			return false
		}
	}
}

func isVersionNeighborByte(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.'
}

// resolveNewsImageURL перетворює playPageImage.url на абсолютний URL.
func resolveNewsImageURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return newsBannerContentBase + raw
}

// newsTimelineImageRe — картинки каруселі timeline.
var newsTimelineImageRe = regexp.MustCompile(
	`(?i)(?:https?://www\.minecraft\.net)?/content/dam/minecraftnet/games/minecraft/[A-Za-z0-9_\-./%]*MC-Updates_Carousel[A-Za-z0-9_\-./%]*\.(?:png|jpe?g|webp)`)

// parseTimelineBannerURL дістає з HTML сторінки timeline першу картинку каруселі й повертає її абсолютний URL.
func parseTimelineBannerURL(html []byte) string {
	m := newsTimelineImageRe.Find(html)
	if m == nil {
		return ""
	}
	return resolveTimelineImageURL(string(m))
}

func resolveTimelineImageURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return newsBannerSiteBase + raw
}

// fetchTimelineBannerURL качає сторінку timeline і повертає URL картинки найновішого оновлення гри.
func fetchTimelineBannerURL() (string, error) {
	data, err := newsBannerGetUA(newsBannerTimelineURL, newsBannerBrowserUA)
	if err != nil {
		return "", fmt.Errorf("minecraft.net timeline: %w", err)
	}
	u := parseTimelineBannerURL(data)
	if u == "" {
		return "", fmt.Errorf("minecraft.net timeline: на сторінці немає картинок каруселі")
	}
	return u, nil
}

// newsImageFromFeed — основний шлях: news.json → новина з номером версії.
func newsImageFromFeed(version string) (string, error) {
	data, err := newsBannerGet(newsBannerNewsURL)
	if err != nil {
		return "", fmt.Errorf("Mojang news: %w", err)
	}
	var feed newsFeed
	if err := json.Unmarshal(data, &feed); err != nil {
		return "", fmt.Errorf("Mojang news: %w", err)
	}
	entry := findNewsForVersion(&feed, version)
	if entry == nil {
		return "", fmt.Errorf("у новинах Mojang немає запису з картинкою для версії %s", version)
	}
	u := resolveNewsImageURL(entry.imageURL())
	if u == "" {
		return "", fmt.Errorf("у новини %q порожній url картинки", entry.Title)
	}
	return u, nil
}

// resolveNewsBannerImageURL шукає URL картинки банера.
func resolveNewsBannerImageURL() (string, error) {
	var reasons []string
	if version, err := fetchLatestRelease(); err != nil {
		reasons = append(reasons, fmt.Sprintf("Mojang-маніфест: %v", err))
	} else if u, err := newsImageFromFeed(version); err == nil {
		return u, nil
	} else {
		reasons = append(reasons, err.Error())
	}
	u, err := fetchTimelineBannerURL()
	if err == nil {
		log.Printf("newsBanner: %s → беру картинку з timeline minecraft.net", strings.Join(reasons, "; "))
		return u, nil
	}
	reasons = append(reasons, err.Error())
	return "", fmt.Errorf("%s", strings.Join(reasons, "; "))
}

// cachePath — <CacheDir>/banners/<sha256(url)>.img.
func (s *Service) cachePath(imageURL string) string {
	sum := sha256.Sum256([]byte(imageURL))
	name := hex.EncodeToString(sum[:16]) + ".img"
	return filepath.Join(s.cacheDir(), newsBannerDirName, name)
}

// loadNewsBannerFromDisk повертає байти з кешу (nil, nil — файлу немає, це «ще не качали», а не помилка).
func loadNewsBannerFromDisk(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	return data, nil
}

// downloadNewsBanner качає картинку в кеш через tmp-файл і rename.
func downloadNewsBanner(imageURL, path string) ([]byte, error) {
	ua := "shaurma-team/shaurma-launcher/2.0 (news-banner)"
	if strings.HasPrefix(imageURL, newsBannerSiteBase) {
		ua = newsBannerBrowserUA
	}
	data, err := newsBannerGetUA(imageURL, ua)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("порожня відповідь від %s", imageURL)
	}
	if err := atomicfile.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	return data, nil
}

// Latest повертає банер останнього релізу як data: URL; завантажує, якщо кеш застарів.
func (s *Service) Latest() (string, error) {
	if data, path, ok := s.cached(); ok {
		return imagemime.DataURL(data, path), nil
	}

	s.news.refreshMu.Lock()
	defer s.news.refreshMu.Unlock()

	if data, path, ok := s.cached(); ok {
		return imagemime.DataURL(data, path), nil
	}

	imageURL, err := resolveNewsBannerImageURL()
	if err != nil {
		return "", err
	}

	path := s.cachePath(imageURL)
	bytes, err := loadNewsBannerFromDisk(path)
	if err != nil {
		log.Printf("newsBanner: кеш недоступний (%v), качаю заново", err)
		bytes = nil
	}
	if bytes == nil {
		bytes, err = downloadNewsBanner(imageURL, path)
		if err != nil {
			return "", err
		}
	}

	s.news.mu.Lock()
	s.news.at = time.Now()
	s.news.imageURL = imageURL
	s.news.cachePath = path
	s.news.mu.Unlock()
	return imagemime.DataURL(bytes, path), nil
}

// cached — швидкий шлях без мережі: TTL гарячий і файл у кеші на місці.
func (s *Service) cached() ([]byte, string, bool) {
	s.news.mu.Lock()
	hot := time.Since(s.news.at) < newsBannerTTL && s.news.imageURL != ""
	path := s.news.cachePath
	s.news.mu.Unlock()
	if !hot || path == "" {
		return nil, "", false
	}
	data, err := loadNewsBannerFromDisk(path)
	if err != nil || data == nil {
		return nil, "", false
	}
	return data, path, true
}

// Service зберігає стан кешу банерів.
type Service struct {
	cacheDir func() string
	news     struct {
		refreshMu sync.Mutex
		mu        sync.Mutex
		at        time.Time
		imageURL  string
		cachePath string
	}
	snap struct {
		mu       sync.Mutex
		at       time.Time
		version  string
		imageURL string
		miss     bool
	}
}

// New створює сервіс банерів, що зберігає картинки в cacheDir()/banners.
func New(cacheDir func() string) *Service {
	return &Service{cacheDir: cacheDir}
}
