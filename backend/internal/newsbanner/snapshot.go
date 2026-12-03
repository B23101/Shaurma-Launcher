package newsbanner

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"shaurma-launcher-backend/internal/imagemime"
	"strconv"
	"strings"
	"time"
)

const (
	snapshotArticleBase   = "https://www.minecraft.net/en-us/article/"
	snapshotAssetBase     = "https://www.minecraft.net/content/dam/minecraftnet/article-asset/"
	snapshotPatchNotes    = "https://launchercontent.mojang.com/v2/javaPatchNotes.json"
	snapshotBannerMaxWalk = 6
	snapshotBannerOKTTL   = 6 * time.Hour
	snapshotBannerMissTTL = 20 * time.Minute
)

var (
	reSnapNew      = regexp.MustCompile(`^(\d+(?:\.\d+)*)-snapshot-(\d+)$`)
	rePreAny       = regexp.MustCompile(`^(\d+(?:\.\d+)*)-pre-?(\d+)$`)
	reRCAny        = regexp.MustCompile(`^(\d+(?:\.\d+)*)-rc-?(\d+)$`)
	reWeekly       = regexp.MustCompile(`^(\d{2})w(\d{2})([a-z])$`)
	reExperimental = regexp.MustCompile(`^(\d+(?:\.\d+)*)-experimental-snapshot-(\d+)$`)
)

func dashVersion(v string) string { return strings.ReplaceAll(v, ".", "-") }

// snapshotArticleSlugs повертає кандидатів slug-а статті minecraft.net для версії з Mojang-маніфесту.
func snapshotArticleSlugs(version string) []string {
	v := strings.ToLower(strings.TrimSpace(version))
	if v == "" {
		return nil
	}
	var out []string
	add := func(s string) {
		for _, e := range out {
			if e == s {
				return
			}
		}
		out = append(out, s)
	}
	switch {
	case reSnapNew.MatchString(v):
		m := reSnapNew.FindStringSubmatch(v)
		add("minecraft-" + dashVersion(m[1]) + "-snapshot-" + m[2])
	case rePreAny.MatchString(v):
		m := rePreAny.FindStringSubmatch(v)
		add("minecraft-" + dashVersion(m[1]) + "-pre-release-" + m[2])
		add("minecraft-" + dashVersion(m[1]) + "-pre-" + m[2])
	case reRCAny.MatchString(v):
		m := reRCAny.FindStringSubmatch(v)
		add("minecraft-" + dashVersion(m[1]) + "-release-candidate-" + m[2])
		add("minecraft-" + dashVersion(m[1]) + "-rc-" + m[2])
	case reWeekly.MatchString(v):
		add("minecraft-snapshot-" + v)
		add("minecraft-" + v)
	case reExperimental.MatchString(v):
		m := reExperimental.FindStringSubmatch(v)
		add("minecraft-" + dashVersion(m[1]) + "-experimental-snapshot-" + m[2])
	}
	generic := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(v, "-")
	generic = strings.Trim(generic, "-")
	if generic != "" {
		add("minecraft-" + generic)
	}
	return out
}

// snapshotHumanTitle: «26.4-snapshot-5» → «26.4 Snapshot 5» (для пошуку в news.json за заголовком).
func snapshotHumanTitle(version string) string {
	v := strings.ToLower(strings.TrimSpace(version))
	switch {
	case reSnapNew.MatchString(v):
		m := reSnapNew.FindStringSubmatch(v)
		return m[1] + " Snapshot " + m[2]
	case rePreAny.MatchString(v):
		m := rePreAny.FindStringSubmatch(v)
		return m[1] + " Pre-Release " + m[2]
	case reRCAny.MatchString(v):
		m := reRCAny.FindStringSubmatch(v)
		return m[1] + " Release Candidate " + m[2]
	}
	return ""
}

// snapshotSlugYear — рік для вгаданого hero-шляху.
func snapshotSlugYear(version string) []int {
	v := strings.TrimSpace(version)
	var years []int
	if m := reWeekly.FindStringSubmatch(strings.ToLower(v)); m != nil {
		if yy, err := strconv.Atoi(m[1]); err == nil {
			years = append(years, 2000+yy)
		}
	} else if i := strings.IndexByte(v, '.'); i > 0 {
		if yy, err := strconv.Atoi(v[:i]); err == nil && yy >= 20 && yy < 100 {
			years = append(years, 2000+yy)
		}
	}
	cur := time.Now().Year()
	years = append(years, cur, cur-1)
	seen := map[int]bool{}
	uniq := years[:0]
	for _, y := range years {
		if !seen[y] {
			seen[y] = true
			uniq = append(uniq, y)
		}
	}
	return uniq
}

var (
	reMetaTag = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	reAttr    = regexp.MustCompile(`(?is)\b([a-z:_-]+)\s*=\s*("([^"]*)"|'([^']*)')`)
)

// parseArticleOGImage дістає абсолютний URL з <meta property="og:image"> (з фолбеком на twitter:image).
func parseArticleOGImage(html []byte) string {
	var twitter string
	for _, tag := range reMetaTag.FindAll(html, -1) {
		attrs := map[string]string{}
		for _, m := range reAttr.FindAllStringSubmatch(string(tag), -1) {
			val := m[3]
			if val == "" {
				val = m[4]
			}
			attrs[strings.ToLower(m[1])] = val
		}
		key := strings.ToLower(attrs["property"])
		if key == "" {
			key = strings.ToLower(attrs["name"])
		}
		content := strings.TrimSpace(strings.ReplaceAll(attrs["content"], "&amp;", "&"))
		if content == "" {
			continue
		}
		switch key {
		case "og:image":
			if u := cleanArticleImage(content); u != "" {
				return u
			}
		case "twitter:image":
			if twitter == "" {
				twitter = cleanArticleImage(content)
			}
		}
	}
	return twitter
}

func cleanArticleImage(raw string) string {
	u := resolveTimelineImageURL(raw)
	low := strings.ToLower(u)
	if u == "" || strings.HasSuffix(low, ".svg") || strings.Contains(low, "/logos/") {
		return ""
	}
	return u
}

// imageFromArticle: стаття minecraft.net → og:image.
func imageFromArticle(slug string) (string, error) {
	data, err := newsBannerGetUA(snapshotArticleBase+slug, newsBannerBrowserUA)
	if err != nil {
		return "", err
	}
	if u := parseArticleOGImage(data); u != "" {
		return u, nil
	}
	return "", fmt.Errorf("у статті %s немає og:image", slug)
}

// imageFromGuessedHero: article-asset/<рік>/<slug>/new-article-hero-image.<ext>.
func imageFromGuessedHero(version, slug string) (string, error) {
	for _, year := range snapshotSlugYear(version) {
		for _, ext := range []string{"jpg", "png", "jpeg", "webp"} {
			u := fmt.Sprintf("%s%d/%s/new-article-hero-image.%s", snapshotAssetBase, year, slug, ext)
			data, err := newsBannerGetUA(u, newsBannerBrowserUA)
			if err != nil {
				continue
			}
			if ct := imagemime.Sniff(data); strings.HasPrefix(ct, "image/") {
				return u, nil
			}
		}
	}
	return "", fmt.Errorf("hero-картинку для %s не вгадано", slug)
}

type javaPatchNotesFeed struct {
	Entries []struct {
		Title   string `json:"title"`
		Type    string `json:"type"`
		Version string `json:"version"`
		Image   *struct {
			URL string `json:"url"`
		} `json:"image"`
	} `json:"entries"`
}

func imageFromPatchNotes(version string) (string, error) {
	data, err := newsBannerGet(snapshotPatchNotes)
	if err != nil {
		return "", fmt.Errorf("javaPatchNotes: %w", err)
	}
	var feed javaPatchNotesFeed
	if err := json.Unmarshal(data, &feed); err != nil {
		return "", fmt.Errorf("javaPatchNotes: %w", err)
	}
	want := strings.ToLower(strings.TrimSpace(version))
	human := strings.ToLower(snapshotHumanTitle(version))
	for _, e := range feed.Entries {
		if e.Image == nil || strings.TrimSpace(e.Image.URL) == "" {
			continue
		}
		if strings.ToLower(strings.TrimSpace(e.Version)) == want ||
			(human != "" && strings.ToLower(strings.TrimSpace(e.Title)) == human) {
			return resolveNewsImageURL(e.Image.URL), nil
		}
	}
	return "", fmt.Errorf("у javaPatchNotes немає %s з картинкою", version)
}

func imageFromNewsFeed(version string) (string, error) {
	human := strings.ToLower(snapshotHumanTitle(version))
	if human == "" {
		return "", fmt.Errorf("версію %s не розпізнано для news.json", version)
	}
	data, err := newsBannerGet(newsBannerNewsURL)
	if err != nil {
		return "", fmt.Errorf("Mojang news: %w", err)
	}
	var feed newsFeed
	if err := json.Unmarshal(data, &feed); err != nil {
		return "", fmt.Errorf("Mojang news: %w", err)
	}
	for i := range feed.Entries {
		if strings.Contains(strings.ToLower(feed.Entries[i].Title), human) && feed.Entries[i].imageURL() != "" {
			return resolveNewsImageURL(feed.Entries[i].imageURL()), nil
		}
	}
	return "", fmt.Errorf("у news.json немає «%s» з картинкою", human)
}

// resolveSnapshotImageURL — повний ланцюжок для однієї версії.
func resolveSnapshotImageURL(version string) (string, error) {
	var reasons []string
	slugs := snapshotArticleSlugs(version)
	for _, slug := range slugs {
		u, err := imageFromArticle(slug)
		if err == nil {
			return u, nil
		}
		reasons = append(reasons, err.Error())
	}
	if len(slugs) > 0 {
		if u, err := imageFromGuessedHero(version, slugs[0]); err == nil {
			return u, nil
		}
	}
	if u, err := imageFromPatchNotes(version); err == nil {
		return u, nil
	} else {
		reasons = append(reasons, err.Error())
	}
	if u, err := imageFromNewsFeed(version); err == nil {
		return u, nil
	} else {
		reasons = append(reasons, err.Error())
	}
	return "", fmt.Errorf("%s: %s", version, strings.Join(reasons, "; "))
}

// recentSnapshotIDs повертає до n найновіших версій типу snapshot (маніфест відсортований від новішого).
func recentSnapshotIDs(n int) ([]string, error) {
	data, err := newsBannerGet(newsBannerManifestURL)
	if err != nil {
		return nil, err
	}
	var m newsBannerManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	var ids []string
	push := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		for _, e := range ids {
			if e == id {
				return
			}
		}
		ids = append(ids, id)
	}
	push(m.Latest.Snapshot)
	for _, v := range m.Versions {
		if v.Type == "snapshot" {
			push(v.ID)
		}
		if len(ids) >= n {
			break
		}
	}
	if len(ids) > n {
		ids = ids[:n]
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("у Mojang-маніфесті немає жодного снапшота")
	}
	return ids, nil
}

// resolveLatestSnapshotImageURL: найновіший снапшот → якщо картинки ще нема, йдемо назад по історії.
func (s *Service) latestSnapshotImageURL() (version, imageURL string, err error) {
	s.snap.mu.Lock()
	age := time.Since(s.snap.at)
	if s.snap.version != "" {
		if !s.snap.miss && age < snapshotBannerOKTTL {
			v, u := s.snap.version, s.snap.imageURL
			s.snap.mu.Unlock()
			return v, u, nil
		}
		if s.snap.miss && age < snapshotBannerMissTTL {
			s.snap.mu.Unlock()
			return "", "", fmt.Errorf("картинку снапшота не знайдено (повторна спроба пізніше)")
		}
	}
	s.snap.mu.Unlock()

	ids, err := recentSnapshotIDs(snapshotBannerMaxWalk)
	if err != nil {
		return "", "", err
	}
	var lastErr error
	for _, id := range ids {
		u, rerr := resolveSnapshotImageURL(id)
		if rerr != nil {
			lastErr = rerr
			log.Printf("snapshotBanner: %v", rerr)
			continue
		}
		s.snap.mu.Lock()
		s.snap.at = time.Now()
		s.snap.version, s.snap.imageURL, s.snap.miss = id, u, false
		s.snap.mu.Unlock()
		return id, u, nil
	}
	s.snap.mu.Lock()
	s.snap.at = time.Now()
	s.snap.version, s.snap.imageURL, s.snap.miss = ids[0], "", true
	s.snap.mu.Unlock()
	return "", "", fmt.Errorf("картинку снапшота не знайдено: %v", lastErr)
}

// Snapshot повертає банер останнього снапшота як data: URL.
func (s *Service) Snapshot() (string, error) {
	_, imageURL, err := s.latestSnapshotImageURL()
	if err != nil {
		return "", err
	}
	path := s.cachePath(imageURL)
	data, lerr := loadNewsBannerFromDisk(path)
	if lerr != nil {
		log.Printf("snapshotBanner: кеш недоступний (%v), качаю заново", lerr)
		data = nil
	}
	if data == nil {
		data, err = downloadNewsBanner(imageURL, path)
		if err != nil {
			return "", err
		}
	}
	return imagemime.DataURL(data, path), nil
}
