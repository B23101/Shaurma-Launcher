package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/gtranslate"
	"shaurma-launcher-backend/internal/model"
)

// BrowserTranslation — результат ШІ-перекладу сторінки проєкту.
type BrowserTranslation struct {
	Lang        string `json:"lang"`
	Description string `json:"description"`
	Body        string `json:"body"`
	FromCache   bool   `json:"fromCache"`
	Created     string `json:"created"`
}

// BrowserReview — результат AI-відгуку про проєкт.
type BrowserReview struct {
	Lang      string   `json:"lang"`
	Review    string   `json:"review"`
	Sources   []string `json:"sources"`
	FromCache bool     `json:"fromCache"`
	Created   string   `json:"created"`
}

// browserAIDir — легасі-тека файлового кешу ШІ (browser-ai/ у теці конфігурації).
func (a *App) browserAIDir() string {
	return filepath.Join(a.cfg.ConfigDir(), "browser-ai")
}

// aiCacheKind — типи кешованих ШІ-відповідей у БД (таблиця browser_ai_cache, колонка kind).
const (
	aiCacheKindTranslation = "translation"
	aiCacheKindReview      = "review"
)

// groqClient — ліниво створюваний клієнт Groq (ключ: env GROQ_API_KEY → groq.key → вбудований дефолт).
func (a *App) groqClient() *ai.GroqClient {
	s := a.cfg.GetSettings()
	return ai.NewGroqClient(s.ConsoleAIKey, a.cfg.ConfigDir(), nil)
}

// groqAPIKeyResolved повертає ключ.
func (a *App) groqAPIKeyResolved() string {
	s := a.cfg.GetSettings()
	if k := strings.TrimSpace(s.ConsoleAIKey); k != "" {
		return k
	}
	if k := ai.ResolveGroqAPIKey(a.cfg.ConfigDir()); k != "" {
		return k
	}
	return ai.DefaultGroqAPIKey
}

// TranslateBrowserProject перекладає опис проєкту (короткий + повний body) мовою lang (uk/en/...).
func (a *App) TranslateBrowserProject(source, projectID, lang string) (BrowserTranslation, error) {
	if lang == "" {
		lang = "uk"
	}
	cacheKey := fmt.Sprintf("v3-%s-%s-%s", cacheKeySafe(source), cacheKeySafe(projectID), cacheKeySafe(lang))

	if st := a.cfg.Store(); st != nil {
		if e, ok, err := st.GetAICache(cacheKey); err == nil && ok {
			var cached BrowserTranslation
			if json.Unmarshal([]byte(e.Data), &cached) == nil && cached.Body != "" {
				cached.FromCache = true
				return cached, nil
			}
		}
	}

	detail, err := a.GetBrowserProjectDetail(source, projectID)
	if err != nil {
		return BrowserTranslation{}, fmt.Errorf("не вдалося отримати проєкт для перекладу: %w", err)
	}

	// Google Translate first: free, keyless and fast; the AI translator stays as a fallback.
	desc, body, err := googleTranslateProject(lang, detail.Description, detail.Body)
	if err != nil {
		if a.groqAPIKeyResolved() == "" {
			return BrowserTranslation{}, fmt.Errorf("переклад не вдався: %w", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		desc, body, err = a.groqClient().TranslateDescription(ctx, langNameForAI(lang), detail.Description, detail.Body)
		if err != nil {
			return BrowserTranslation{}, fmt.Errorf("переклад не вдався: %w", err)
		}
	}
	if body == "" {
		body = detail.Body
	}
	if desc == "" {
		desc = detail.Description
	}

	res := BrowserTranslation{
		Lang:        lang,
		Description: desc,
		Body:        body,
		Created:     time.Now().Format(time.RFC3339),
	}

	if st := a.cfg.Store(); st != nil {
		if data, err := json.Marshal(res); err == nil {
			_ = st.SaveAICache(aiCacheKindTranslation, cacheKey, string(data))
		}
	} else {
		dir := filepath.Join(a.browserAIDir(), "translations")
		_ = os.MkdirAll(dir, 0755)
		if data, err := json.Marshal(res); err == nil {
			_ = os.WriteFile(filepath.Join(dir, cacheKey+".json"), data, 0644)
		}
	}
	return res, nil
}

func googleTranslateProject(lang, description, body string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	desc, err := gtranslate.Text(ctx, description, lang)
	if err != nil {
		return "", "", err
	}
	out, err := gtranslate.Markdown(ctx, body, lang)
	if err != nil {
		return "", "", err
	}
	return desc, out, nil
}

// GetBrowserProjectReview генерує відгук про проєкт.
func (a *App) GetBrowserProjectReview(source, projectID, lang string) (BrowserReview, error) {
	if lang == "" {
		lang = "uk"
	}
	cacheKey := fmt.Sprintf("v3-%s-%s-%s", cacheKeySafe(source), cacheKeySafe(projectID), cacheKeySafe(lang))

	if st := a.cfg.Store(); st != nil {
		if e, ok, err := st.GetAICache(cacheKey); err == nil && ok {
			var cached BrowserReview
			if json.Unmarshal([]byte(e.Data), &cached) == nil && cached.Review != "" {
				cached.FromCache = true
				return cached, nil
			}
		}
	}

	detail, err := a.GetBrowserProjectDetail(source, projectID)
	if err != nil {
		return BrowserReview{}, fmt.Errorf("не вдалося отримати проєкт для відгуку: %w", err)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Проєкт: %s (%s)\n", detail.Name, detail.ProjectType)
	fmt.Fprintf(&sb, "Джерело: %s\n", source)
	fmt.Fprintf(&sb, "Автор: %s\n", detail.Author)
	fmt.Fprintf(&sb, "Завантажень: %d, підписників: %d\n", detail.Downloads, detail.Followers)
	if len(detail.Categories) > 0 {
		fmt.Fprintf(&sb, "Категорії: %s\n", strings.Join(detail.Categories, ", "))
	}
	if len(detail.MCVersions) > 0 {
		vers := detail.MCVersions
		if len(vers) > 12 {
			vers = vers[:12]
		}
		fmt.Fprintf(&sb, "Версії Minecraft: %s\n", strings.Join(vers, ", "))
	}
	if len(detail.Loaders) > 0 {
		fmt.Fprintf(&sb, "Лоадери: %s\n", strings.Join(detail.Loaders, ", "))
	}
	if detail.Description != "" {
		desc := detail.Description
		if len(desc) > 1000 {
			desc = desc[:1000] + "…"
		}
		fmt.Fprintf(&sb, "Короткий опис: %s\n", desc)
	}
	if detail.Body != "" {
		bodyTxt := stripMarkdownHTML(detail.Body)
		if len(bodyTxt) > 2500 {
			bodyTxt = bodyTxt[:2500] + "…"
		}
		fmt.Fprintf(&sb, "Повний опис:\n%s\n", bodyTxt)
	}
	if detail.Published != "" {
		fmt.Fprintf(&sb, "Опубліковано: %s\n", detail.Published)
	}
	if detail.Updated != "" {
		fmt.Fprintf(&sb, "Оновлено: %s\n", detail.Updated)
	}

	searchQuery := detail.Name + " minecraft " + detail.ProjectType + " review"
	sources := ai.SearchWeb(context.Background(), searchQuery, 5)
	if len(sources) > 0 {
		sb.WriteString("\nЗгадки у веб-пошуку:\n")
		for _, s := range sources {
			fmt.Fprintf(&sb, "- %s\n", s)
		}
	}

	if a.groqAPIKeyResolved() == "" {
		return BrowserReview{}, fmt.Errorf("ШІ-ключ (Groq) не вбудовано у цю збірку лаунчера — відгук недоступний. Додайте ключ у Налаштуваннях або передайте -GroqApiKey при збірці")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	review, err := a.groqClient().WriteProjectReview(ctx, langNameForAI(lang), sb.String())
	if err != nil {
		return BrowserReview{}, fmt.Errorf("AI-відгук не вдався: %w", err)
	}

	res := BrowserReview{
		Lang:    lang,
		Review:  review,
		Sources: sources,
		Created: time.Now().Format(time.RFC3339),
	}

	if st := a.cfg.Store(); st != nil {
		if data, err := json.Marshal(res); err == nil {
			_ = st.SaveAICache(aiCacheKindReview, cacheKey, string(data))
		}
	} else {
		dir := filepath.Join(a.browserAIDir(), "reviews")
		_ = os.MkdirAll(dir, 0755)
		if data, err := json.Marshal(res); err == nil {
			_ = os.WriteFile(filepath.Join(dir, cacheKey+".json"), data, 0644)
		}
	}
	return res, nil
}

// cleanupOldCacheFiles прибирає файли кешу старого формату (без заданого префікса) у вказаній теці.
func (a *App) cleanupOldCacheFiles(dir, prefix string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".json") && !strings.HasPrefix(name, prefix) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// cacheKeySafe — безпечний сегмент імені файлу кешу.
func cacheKeySafe(s string) string {
	replacer := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", " ", "_")
	return replacer.Replace(s)
}

// stripMarkdownHTML прибирає markdown-розмітку та HTML-теги з тексту (повний опис проєкту).
func stripMarkdownHTML(s string) string {
	r := s
	r = strings.ReplaceAll(r, "<br>", "\n")
	r = strings.ReplaceAll(r, "<br/>", "\n")
	r = strings.ReplaceAll(r, "<br />", "\n")
	r = strings.ReplaceAll(r, "</p>", "\n")
	r = strings.ReplaceAll(r, "</h1>", "\n")
	r = strings.ReplaceAll(r, "</h2>", "\n")
	r = strings.ReplaceAll(r, "</h3>", "\n")
	r = strings.ReplaceAll(r, "</h4>", "\n")
	r = strings.ReplaceAll(r, "</li>", "\n")
	r = strings.ReplaceAll(r, "</ul>", "\n")
	r = strings.ReplaceAll(r, "</ol>", "\n")
	r = strings.ReplaceAll(r, "</tr>", "\n")
	r = strings.ReplaceAll(r, "</td>", " | ")
	r = strings.ReplaceAll(r, "</th>", " | ")
	r = smdTagsRe.ReplaceAllString(r, "")
	r = smdEntRe.ReplaceAllString(r, " ")
	r = smdMDRe.ReplaceAllString(r, "")
	r = smdItalicRe.ReplaceAllString(r, "$1$2$3")
	r = strings.ReplaceAll(r, "###", "")
	r = strings.ReplaceAll(r, "##", "")
	r = strings.ReplaceAll(r, "#", "")
	r = smdImgRe.ReplaceAllString(r, " ")
	r = smdLinkRe.ReplaceAllString(r, " ")
	r = strings.ReplaceAll(r, "> ", "")
	r = strings.ReplaceAll(r, "* ", "• ")
	r = strings.ReplaceAll(r, "- ", "• ")
	r = smdBlankRe.ReplaceAllString(r, "\n\n")
	return strings.TrimSpace(r)
}

// Package-level regex-и для stripMarkdownHTML.
var (
	smdTagsRe   = regexp.MustCompile(`<[^>]*>`)
	smdEntRe    = regexp.MustCompile(`&[a-zA-Z#0-9]+;`)
	smdMDRe     = regexp.MustCompile(`(?:\*\*|__|~~|` + "`" + `+)[^` + "`" + `\n]*`)
	smdItalicRe = regexp.MustCompile(`(^|\s)\*([^*\n]+)\*(\s|$)`)
	smdImgRe    = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	smdLinkRe   = regexp.MustCompile(`\[[^\]]*\]\([^)]*\)`)
	smdBlankRe  = regexp.MustCompile(`\n{3,}`)
)

// langNameForAI — людська назва мови для промту Groq.
func langNameForAI(lang string) string {
	switch strings.ToLower(lang) {
	case "uk", "ua":
		return "українська"
	case "en":
		return "англійська"
	case "pl":
		return "польська"
	case "de":
		return "німецька"
	case "fr":
		return "французька"
	case "es":
		return "іспанська"
	case "ru":
		return "російська"
	default:
		return "українська"
	}
}

// BrowserAuthor — профіль автора/організації для сторінки автора.
type BrowserAuthor struct {
	Source     string `json:"source"`
	AuthorID   string `json:"authorId"`
	Username   string `json:"username"`
	Name       string `json:"name"`
	Avatar     string `json:"avatar"`
	Bio        string `json:"bio"`
	Role       string `json:"role"`
	Created    string `json:"created"`
	IsOrg      bool   `json:"isOrg"`
	HasProfile bool   `json:"hasProfile"`
	ProfileURL string `json:"profileUrl"`
}

// GetBrowserAuthor повертає профіль автора.
func (a *App) GetBrowserAuthor(source, authorID, fallbackName string) (BrowserAuthor, error) {
	switch source {
	case "modrinth":
		if p, err := a.modrinth.GetUserProfile(authorID); err == nil && p.ID != "" {
			url := "https://modrinth.com/user/" + p.Username
			return BrowserAuthor{
				Source: source, AuthorID: p.ID, Username: p.Username,
				Name: firstNonEmpty(p.Name, p.Username), Avatar: p.AvatarURL,
				Bio: p.Bio, Role: p.Role, Created: p.Created,
				HasProfile: true, ProfileURL: url,
			}, nil
		}
		if o, err := a.modrinth.GetOrganizationProfile(authorID); err == nil && o.ID != "" {
			url := "https://modrinth.com/organization/" + o.Slug
			return BrowserAuthor{
				Source: source, AuthorID: o.ID, Username: o.Slug, Name: o.Name,
				Avatar: o.IconURL, Bio: o.Description, Created: o.Created,
				IsOrg: true, HasProfile: true, ProfileURL: url,
			}, nil
		}
		return BrowserAuthor{Source: source, AuthorID: authorID, Username: fallbackName, Name: fallbackName, HasProfile: false}, nil

	case "curseforge":
		return BrowserAuthor{
			Source: source, AuthorID: authorID, Username: fallbackName,
			Name: fallbackName, HasProfile: false,
			ProfileURL: "https://www.curseforge.com/members/" + fallbackName + "/projects",
		}, nil

	default:
		return BrowserAuthor{}, fmt.Errorf("невідоме джерело: %s", source)
	}
}

// GetBrowserAuthorProjects повертає всі проєкти автора (для сторінки автора) у вигляді карток браузера.
func (a *App) GetBrowserAuthorProjects(source, authorID string) []model.BrowserEntry {
	switch source {
	case "modrinth":
		if projects, err := a.modrinth.GetUserProjects(authorID); err == nil && len(projects) > 0 {
			return modrinthUserProjectsToEntries(projects)
		}
		if projects, err := a.modrinth.GetOrganizationProjects(authorID); err == nil {
			return modrinthUserProjectsToEntries(projects)
		}
		return nil

	case "curseforge":
		if !custompack.CurseForgeAvailable() {
			return nil
		}
		id, err := strconv.Atoi(authorID)
		if err != nil {
			return nil
		}
		projects, err := a.cfClient().SearchProjectsByAuthor(id, "downloads", 50)
		if err != nil {
			return nil
		}
		out := make([]model.BrowserEntry, 0, len(projects))
		for _, p := range projects {
			entry := custompack.CFToBrowserEntry(p, custompack.ProjectTypeForClass(p.ClassID))
			if len(p.Authors) > 0 {
				entry.Author = p.Authors[0].Name
			}
			out = append(out, entry)
		}
		return out

	default:
		return nil
	}
}

// modrinthUserProjectsToEntries конвертує проєкти автора у картки браузера.
func modrinthUserProjectsToEntries(projects []api.ModrinthUserProject) []model.BrowserEntry {
	out := make([]model.BrowserEntry, 0, len(projects))
	for _, p := range projects {
		entry := model.BrowserEntry{
			ID:          p.Slug,
			ProjectID:   p.ID,
			Name:        p.Title,
			Type:        p.ProjectType,
			Description: p.Description,
			Downloads:   p.Downloads,
			Followers:   p.Follows,
			IconURL:     p.IconURL,
			Source:      "modrinth",
			Author:      p.Author,
		}
		if len(p.Versions) > 0 {
			entry.MCVersion = p.Versions[0]
		}
		out = append(out, entry)
	}
	return out
}
