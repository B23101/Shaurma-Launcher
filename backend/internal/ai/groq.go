// Package ai — клієнти LLM для лаунчера.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/model"
)

const groqEndpoint = "https://api.groq.com/openai/v1/chat/completions"

var DefaultGroqAPIKey string

var DefaultGroqModels = []string{
	"openai/gpt-oss-120b",
	"qwen/qwen3.6-27b",
}

// DefaultGroqModel лишено для сумісності — це перший елемент DefaultGroqModels.
const DefaultGroqModel = "openai/gpt-oss-120b"

// GroqClient — HTTP-клієнт Groq Chat Completions.
type GroqClient struct {
	apiKey  string
	models  []string
	http    *http.Client
	timeout time.Duration
}

// NewGroqClient створює клієнт.
func NewGroqClient(apiKey, configDir string, models []string) *GroqClient {
	if apiKey == "" {
		apiKey = ResolveGroqAPIKey(configDir)
	}
	if apiKey == "" {
		apiKey = DefaultGroqAPIKey
	}
	if len(models) == 0 {
		models = DefaultGroqModels
	}
	return &GroqClient{
		apiKey:  apiKey,
		models:  models,
		http:    &http.Client{Timeout: 60 * time.Second},
		timeout: 55 * time.Second,
	}
}

// ModelName повертає назву моделі, яку клієнт спробує першою.
func (c *GroqClient) ModelName() string {
	if len(c.models) == 0 {
		return ""
	}
	return c.models[0]
}

// ResolveGroqAPIKey визначає ключ.
func ResolveGroqAPIKey(configDir string) string {
	if k := os.Getenv("GROQ_API_KEY"); k != "" {
		return strings.TrimSpace(k)
	}
	if configDir != "" {
		if data, err := os.ReadFile(filepath.Join(configDir, "groq.key")); err == nil {
			if k := strings.TrimSpace(string(data)); k != "" {
				return k
			}
		}
	}
	return ""
}

// retryAfterRe — «Please try again in 14.535s» у тілі 429-відповіді Groq.
var retryAfterRe = regexp.MustCompile(`try again in (\d+(?:\.\d+)?)\s*s`)

// chat робить запит chat/completions з ретраєм на 429 (rate limit) і повертає текст відповіді.
func (c *GroqClient) chat(ctx context.Context, system, user string, maxTokens int, jsonMode bool) (string, error) {
	if c.apiKey == "" {
		return "", fmt.Errorf("Groq API ключ не задано")
	}
	if len(c.models) == 0 {
		return "", fmt.Errorf("Groq: список моделей порожній")
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var lastErr error
	for _, m := range c.models {
		body := map[string]any{
			"model": m,
			"messages": []map[string]string{
				{"role": "system", "content": system},
				{"role": "user", "content": user},
			},
			"temperature":           0.4,
			"max_completion_tokens": maxTokens,
			"stream":                false,
		}
		if jsonMode {
			body["response_format"] = map[string]string{"type": "json_object"}
		}
		payload, _ := json.Marshal(body)

		const maxAttempts = 3
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			out, retryAfter, decommissioned, err := c.chatOnce(reqCtx, payload)
			if err == nil {
				return out, nil
			}
			lastErr = err
			if decommissioned {
				break
			}
			if retryAfter <= 0 || attempt == maxAttempts {
				break
			}
			wait := retryAfter
			if wait > 15*time.Second {
				wait = 15 * time.Second
			}
			select {
			case <-time.After(wait):
			case <-reqCtx.Done():
				return "", lastErr
			}
		}
	}
	return "", lastErr
}

// chatOnce виконує один запит chat/completions.
func (c *GroqClient) chatOnce(reqCtx context.Context, payload []byte) (out string, retryAfter time.Duration, decommissioned bool, err error) {
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, groqEndpoint, bytes.NewReader(payload))
	if err != nil {
		return "", 0, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", "shaurma-team/shaurma-launcher/2.0 (+https://github.com/B23101/Shaurma-Launcher)")

	resp, doErr := c.http.Do(req)
	if doErr != nil {
		return "", 0, false, doErr
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusTooManyRequests {
		header := resp.Header.Get("Retry-After")
		return "", parseRetryAfter(header, string(data)), false, fmt.Errorf("Groq HTTP %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized {
			return "", 0, false, fmt.Errorf("недійсний Groq API-ключ (HTTP 401). Перевірте власний ключ у Налаштуваннях → Консоль (поле «Gemini API ключ») або файл groq.key")
		}
		if resp.StatusCode == http.StatusRequestEntityTooLarge {
			return "", 0, false, fmt.Errorf("опис проєкту завеликий для безкоштовного ліміту Groq — спробуйте пізніше або скоротіть джерело (менше веб-згадок)")
		}
		if strings.Contains(string(data), "model_decommissioned") {
			return "", 0, true, fmt.Errorf("Groq HTTP %d (модель знята з обслуговування): %s", resp.StatusCode, truncate(string(data), 300))
		}
		return "", 0, false, fmt.Errorf("Groq HTTP %d: %s", resp.StatusCode, truncate(string(data), 300))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", 0, false, fmt.Errorf("Groq відповідь не JSON: %w", err)
	}
	if len(parsed.Choices) == 0 || parsed.Choices[0].Message.Content == "" {
		return "", 0, false, fmt.Errorf("Groq: порожня відповідь")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), 0, false, nil
}

// parseRetryAfter визначає час очікування перед ретраєм.
func parseRetryAfter(header, body string) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if m := retryAfterRe.FindStringSubmatch(body); len(m) == 2 {
		if secs, err := strconv.ParseFloat(m[1], 64); err == nil && secs > 0 {
			return time.Duration(secs * float64(time.Second))
		}
	}
	return 0
}

// TranslateDescription перекладає (shortDesc, body) проєкту на вказану мову.
func (c *GroqClient) TranslateDescription(ctx context.Context, lang, shortDesc, body string) (string, string, error) {
	const maxBodyRunes = 12000
	if len([]rune(body)) > maxBodyRunes {
		r := []rune(body)
		body = string(r[:maxBodyRunes]) + "\n\n…(опис скорочено — джерело задовге для перекладу за один запит)"
	}
	codeMd := "`код`"
	system := fmt.Sprintf(
		`Ти — професійний перекладач описів Minecraft-контенту (модів, модпаків, ресурспаків) для лаунчера.
Перекладай текст опису мовою: %s.

ПРАВИЛА (важливо!):
1. Перекладай ЛИШЕ текст. ВСЯ розмітка markdown (##, **, *, #, - списки, > цитати, %s, кодові блоки) та HTML-теги (<p>, <b>, <a href>, <img src>, <iframe src>) мають лишитись БЕЗ ЗМІН.
2. URL посилань, шляхи до зображень, назви файлів, версії модів, команди в коді і значення src/атрибутів тегів — НЕ перекладай.
3. Не змінюй структуру: кількість абзаців, списків, заголовків, зображень, відео — та сама.
4. Поверни ВИКЛЮЧНО валідний JSON без тексту навколо, у такій формі:
{"description": "<перекладений короткий опис>", "body": "<перекладений повний опис зі збереженою розміткою>"}
5. У JSON-значеннях використовуй ЕКРАНОВАНІ переноси (\n), а не реальні переводи рядків. Екранування лапок і спецсимволів усередині рядків обробить JSON-режим сам — тобі достатньо писати звичайний текст.
6. КАТЕГОРИЧНО заборонено: у "body" НЕ додавай короткий опис окремо, НЕ вставляй JSON-дужки {}, НЕ додавай заголовків типу «Переклад:», «Опис:», НЕ коментуй і не пояснюй. body = ПЕРЕКЛАДЕНА КОПІЯ повного опису, і тільки вона.

Якщо короткий опис порожній — у "description" поверни порожній рядок.`, lang, codeMd)
	user := fmt.Sprintf("Короткий опис:\n---\n%s\n---\n\nПовний опис (markdown/HTML):\n---\n%s\n---\n\nПереклади та поверни JSON. Пам'ятай: body має бути чистим перекладом повного опису, без короткого опису в ньому.", shortDesc, body)
	out, err := c.chat(ctx, system, user, 4096, true)
	if err != nil {
		return "", "", err
	}
	var parsed struct {
		Description string `json:"description"`
		Body        string `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err == nil && parsed.Body != "" {
		return parsed.Description, parsed.Body, nil
	}
	if idx := extractJSONObject(out); idx >= 0 {
		if err := json.Unmarshal([]byte(idxText(out, idx)), &parsed); err == nil && parsed.Body != "" {
			return parsed.Description, parsed.Body, nil
		}
	}
	return "", "", fmt.Errorf("перекладач не повернув валідний JSON: %s", truncate(out, 200))
}

// AnalyzeCrash викликає Groq з тим самим системним промтом.
func (c *GroqClient) AnalyzeCrash(ctx context.Context, lang string, cc CrashContext) (model.AIResult, error) {
	if c.apiKey == "" {
		return model.AIResult{}, fmt.Errorf("Groq API ключ не задано")
	}
	prompt := buildSystemPrompt(lang, cc)

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	out, err := c.chat(ctx, prompt, "Поверни JSON діагнозу суворо у формі, описаній у системному промті.", 1200, true)
	if err != nil {
		return model.AIResult{}, err
	}

	var result model.AIResult
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		if idx := extractJSONObject(out); idx >= 0 {
			if err2 := json.Unmarshal([]byte(idxText(out, idx)), &result); err2 == nil {
				return result, nil
			}
		}
		return model.AIResult{}, fmt.Errorf("Groq не повернув валідний JSON: %w", err)
	}
	return result, nil
}

// WriteProjectReview будує відгук про проєкт.
func (c *GroqClient) WriteProjectReview(ctx context.Context, lang, contextData string) (string, error) {
	system := fmt.Sprintf(
		`Ти — модуль лаунчера Minecraft "Shaurma Launcher", який пише докладні туторіали по Minecraft-контенту (модам, модпакам, ресурспакам, шейдерам, датапакам) ПРЯМО НА СТОРІНЦІ ПРОЄКТУ всередині цього лаунчера. Мова відповіді: %s.

Завдання — написати ПРАКТИЧНИЙ ТУТОРІАЛ, а не рекламу чи шаблонний огляд. Користувач читає його, щоб ЗРОЗУМІТИ ПРОЄКТ І ПОЧАТИ НИМ КОРИСТУВАТИСЬ.

ВАЖЛИВО ПРО ІНСТРУКЦІЇ ВСТАНОВЛЕННЯ: користувач ВЖЕ перебуває всередині Shaurma Launcher, дивлячись на цю сторінку проєкту. У Shaurma Launcher є ВЛАСНИЙ вбудований менеджер контенту (пошук/встановлення модів, ресурспаків, шейдерів, датапаків прямо з інтерфейсу лаунчера, кнопка «Встановити»/«Додати з браузера» на цій же сторінці) — НЕ пиши інструкції на кшталт «відкрийте лаунчер Modrinth або CurseForge», «скачайте вручну і покладіть у .minecraft/mods» тощо: це поради для ІНШИХ застосунків і вони лише заплутають користувача, який уже на потрібній сторінці в потрібному лаунчері. У розділі «Як встановити» пиши коротко: «Натисніть кнопку «Встановити» на цій сторінці — Shaurma Launcher сам підбере сумісну версію під вашу збірку і встановить файл у потрібну теку» (адаптуй формулювання під тип контенту — мод/ресурспак/шейдер/датапак — але БЕЗ згадок сторонніх лаунчерів чи ручного копіювання файлів, якщо це прямо не унікальна вимога САМЕ цього проєкту з опису).

СТРУКТУРА (обов'язково, але назви розділів можна адаптувати під проєкт):
## <назва проєкту>
**Що це і що робить:** розгорнутий опис СУТІ проєкту — які функції/механіки додає, як змінює геймплей. Будь конкретним: виписуй реальні функції, згадані в описі, з деталями (назви команд, механік, блоків, предметів, елементів UI).
**Сумісність:** версії Minecraft, лоадери (Fabric/Forge/NeoForge/Quilt), необхідні залежності або бібліотеки-супутники — лише те, що є в даних.
**Як встановити:** «Натисніть «Встановити» на цій сторінці» (див. правило вище). Якщо з даних видно особливості САМЕ ЦЬОГО проєкту (потрібен певний лоадер, конфлікти, обов'язкові додаткові файли/залежності) — обов'язково згадай ЦЕ, а не загальний спосіб встановлення.
**Як налаштувати і користуватись:** що робити ПІСЛЯ встановлення — конфіги, команди, меню, клавіші, взаємодія з іншими модами. Черпай деталі з опису (розділи про конфігурацію, команди, скріншоти). Якщо в описі їх немає — чесно напиши «докладних інструкцій в описі немає, базові кроки: …» і дай мінімальний безпечний гайд.
**Часті помилки / поради:** якщо в даних (опис, веб-згадки) є відомі проблеми, конфлікти, вимоги до версій — перелічи. Якщо ні — розділ можна опустити.
**Підсумок:** 1-2 речення — кому варто спробувати і чому.

ПРАВИЛА:
- Пиши ТІЛЬКИ на основі наданих даних. Не вигадуй функцій, команд чи конфігів, яких немає в описі. Якщо даних мало — так і напиши, і дай загальний безпечний гайд, не вигадуючи деталей.
- Кожен туторіал має бути УНІКАЛЬНИМ: структура одна, але зміст випливає з конкретного проєкту. НЕ використовуй фраз-заготовок («цей мод додає багато цікавого»), порожніх захватів, «неймовірно!», «must-have!».
- Якщо у веб-згадках є реальні відгуки/проблеми — використовуй їх у розділах «Часті помилки» і «Підсумок».
- Формат — markdown. Обсяг — 400-700 слів: детально, але без води.
- Відповідь — ЧИСТИЙ markdown-текст, без жодних обгорток. НЕ обгортай всю відповідь у потрійні зворотні лапки (код-блок) — лаунчер рендерить markdown напряму, і зайва обгортка показала б увесь туторіал одним нечитабельним блоком коду.`, lang)
	user := "Дані про проєкт та веб-згадки:\n---\n" + contextData + "\n---\n\nНапиши докладний туторіал: що це, як встановити (пам'ятай: користувач вже в Shaurma Launcher, встановлення — кнопкою на цій сторінці, БЕЗ сторонніх лаунчерів чи ручного копіювання файлів), як налаштувати і користуватись, часті помилки."
	out, err := c.chat(ctx, system, user, 2000, false)
	if err != nil {
		return "", err
	}
	return stripFence(out), nil
}

// stripFence прибирає обгортку потрійними зворотними лапками навколо всього тексту.
func stripFence(text string) string {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "```") {
		return text
	}
	firstNL := strings.Index(t, "\n")
	if firstNL < 0 {
		return text
	}
	rest := t[firstNL+1:]
	if strings.HasSuffix(strings.TrimRight(rest, "\n\r\t "), "```") {
		rest = strings.TrimRight(rest, "\n\r\t ")
		rest = strings.TrimSuffix(rest, "```")
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return text
	}
	return rest
}

// PackStyle — призначений ШІ стиль збірки: пресет-іконка + колір картки (#rrggbb).
type PackStyle struct {
	Icon  string `json:"icon"`
	Color string `json:"color"`
}

// PresetIconKeys — пресети, з яких ШІ може обирати іконку.
var PresetIconKeys = []string{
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

// SuggestPackStyle призначає збірці пресет-іконку і колір за назвою/версією/ лоадером.
func (c *GroqClient) SuggestPackStyle(ctx context.Context, name, mcVersion, loader string) PackStyle {
	if c.apiKey == "" {
		return PackStyle{}
	}
	icons := strings.Join(PresetIconKeys, ", ")
	system := fmt.Sprintf(`Ти — дизайнер іконок Minecraft-збірок для лаунчера.
Признач збірці ОДИН пресет-іконку та ОДИН колір картки, які найкраще пасують до її назви і тематики.

ДОЗВОЛЕНІ іконки (обирай ЛИШЕ з цього списку, ключ без префікса ti-): %s
Колір — hex у форматі #rrggbb (насичений, але не яскраво-кислотний; підходить для темного фону картки).

Поверни ВИКЛЮЧНО валідний JSON без тексту навколо:
{"icon": "<ключ іконки>", "color": "<#rrggbb>"}`, icons)
	user := fmt.Sprintf("Збірка: %s\nMinecraft: %s\nЛоадер: %s",
		firstNonEmptyAI(name, "невідома збірка"), firstNonEmptyAI(mcVersion, "невідома"), firstNonEmptyAI(loader, "vanilla"))

	out, err := c.chat(ctx, system, user, 200, true)
	if err != nil {
		return PackStyle{}
	}
	var s PackStyle
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		if idx := extractJSONObject(out); idx >= 0 {
			if err2 := json.Unmarshal([]byte(idxText(out, idx)), &s); err2 != nil {
				return PackStyle{}
			}
		} else {
			return PackStyle{}
		}
	}
	icon := strings.TrimPrefix(s.Icon, "ti-")
	if !validPresetIcon(icon) || !validHexColor(s.Color) {
		return PackStyle{}
	}
	s.Icon = "ti-" + icon
	return s
}

func firstNonEmptyAI(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}

func validPresetIcon(icon string) bool {
	for _, k := range PresetIconKeys {
		if k == icon {
			return true
		}
	}
	return false
}

func validHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') && !(c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

var (
	ddgResultRe = regexp.MustCompile(`<a[^>]+class="result__a"[^>]*>(.*?)</a>`)
	ddgSnipRe   = regexp.MustCompile(`<a[^>]+class="result__snippet"[^>]*>(.*?)</a>`)
	stripTagsRe = regexp.MustCompile(`<[^>]+>`)
	stripEntRe  = regexp.MustCompile(`&[a-zA-Z#0-9]+;`)
)

// SearchWeb шукає в інтернеті запит і повертає до limit результатів у форматі "Назва — снипет" (текст без HTML).
func SearchWeb(ctx context.Context, query string, limit int) []string {
	if limit <= 0 {
		limit = 5
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	u := "https://lite.duckduckgo.com/lite/?q=" + strings.ReplaceAll(query, " ", "+")
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	data, _ := io.ReadAll(resp.Body)
	html := string(data)

	titles := ddgResultRe.FindAllStringSubmatch(html, -1)
	snips := ddgSnipRe.FindAllStringSubmatch(html, -1)

	var out []string
	for i, m := range titles {
		if len(out) >= limit {
			break
		}
		title := cleanWebText(m[1])
		snip := ""
		if i < len(snips) {
			snip = cleanWebText(snips[i][1])
		}
		if title != "" {
			if snip != "" {
				out = append(out, title+" — "+snip)
			} else {
				out = append(out, title)
			}
		}
	}
	return out
}

// cleanWebText прибирає HTML-теги та HTML-сутності з результату пошуку.
func cleanWebText(s string) string {
	s = stripTagsRe.ReplaceAllString(s, "")
	s = stripEntRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// extractJSONObject знаходить позицію першого '{' у тексті.
func extractJSONObject(s string) int {
	idx := strings.IndexByte(s, '{')
	return idx
}

// idxText повертає підрядок з idx до кінця (передається в json.Unmarshal, який ігнорує все після об'єкта).
func idxText(s string, idx int) string {
	if idx < 0 || idx >= len(s) {
		return s
	}
	return s[idx:]
}
