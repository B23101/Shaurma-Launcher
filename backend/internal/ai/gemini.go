// Package ai — клієнт Google Gemini API для аналізу крашів гри.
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
	"strings"
	"time"

	"shaurma-launcher-backend/internal/model"
)

const geminiEndpoint = "https://generativelanguage.googleapis.com/v1beta/models"

// DefaultModels — порядок спроб моделей (послідовно, перша успішна виграє).
var DefaultModels = []string{
	"gemini-4-hydrogen",
	"gemini-3.5-flash-lite",
	"gemini-3.1-flash-lite",
	"gemini-2.5-flash-lite",
	"gemini-3.8-flash",
	"gemini-3.7-flash",
	"gemini-3.6-flash",
	"gemini-3.5-flash",
	"gemini-2.5-flash",
}

// DefaultAPIKey — ключ API за замовчуванням.
var DefaultAPIKey string

// Client — HTTP-клієнт Gemini.
type Client struct {
	apiKey  string
	models  []string
	http    *http.Client
	timeout time.Duration
}

// NewClient створює клієнт.
func NewClient(apiKey, configDir string, models []string) *Client {
	if apiKey == "" {
		apiKey = ResolveAPIKey(configDir)
	}
	if len(models) == 0 {
		models = DefaultModels
	}
	return &Client{
		apiKey:  apiKey,
		models:  models,
		http:    &http.Client{Timeout: 20 * time.Second},
		timeout: 15 * time.Second,
	}
}

// ResolveAPIKey визначає ключ: env GEMINI_API_KEY → файл gemini.key → вбудований дефолт.
func ResolveAPIKey(configDir string) string {
	if k := os.Getenv("GEMINI_API_KEY"); k != "" {
		return strings.TrimSpace(k)
	}
	if configDir != "" {
		if data, err := os.ReadFile(filepath.Join(configDir, "gemini.key")); err == nil {
			if k := strings.TrimSpace(string(data)); k != "" {
				return k
			}
		}
	}
	return DefaultAPIKey
}

// SaveAPIKey записує ключ у <configDir>/gemini.key.
func SaveAPIKey(configDir, key string) error {
	if configDir == "" || key == "" {
		return nil
	}
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(configDir, "gemini.key"), []byte(strings.TrimSpace(key)), 0600)
}

// AnalyzeCrash викликає Gemini з системним промтом.
func (c *Client) AnalyzeCrash(ctx context.Context, lang string, cc CrashContext) (model.AIResult, error) {
	if c.apiKey == "" {
		return model.AIResult{}, fmt.Errorf("Gemini API ключ не задано")
	}
	prompt := buildSystemPrompt(lang, cc)

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	var lastErr error
	for _, m := range c.models {
		res, err := c.generateContent(ctx, m, prompt)
		if err == nil {
			res.Model = m
			return res, nil
		}
		lastErr = err
	}
	return model.AIResult{}, fmt.Errorf("всі моделі Gemini недоступні: %w", lastErr)
}

// generateContent робить один запит generateContent до конкретної моделі.
func (c *Client) generateContent(ctx context.Context, modelName, prompt string) (model.AIResult, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	body := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]any{{"text": prompt}}},
		},
		"generationConfig": map[string]any{
			"temperature":      0.2,
			"maxOutputTokens":  4096,
			"responseMimeType": "application/json",
		},
	}
	payload, _ := json.Marshal(body)

	url := fmt.Sprintf("%s/%s:generateContent", geminiEndpoint, modelName)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return model.AIResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	// Ключ лише в заголовку: URL потрапляє в тексти мережевих помилок, які бачить гравець.
	req.Header.Set("x-goog-api-key", c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return model.AIResult{}, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized {
			return model.AIResult{}, fmt.Errorf("недійсний Gemini API-ключ (HTTP 401). Перевірте власний ключ у Налаштуваннях → Консоль (поле «Gemini API ключ») або файл gemini.key")
		}
		return model.AIResult{}, fmt.Errorf("Gemini %s HTTP %d: %s", modelName, resp.StatusCode, truncate(string(data), 200))
	}

	var geminiResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(data, &geminiResp); err != nil {
		return model.AIResult{}, fmt.Errorf("Gemini відповідь не JSON: %w", err)
	}
	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return model.AIResult{}, fmt.Errorf("Gemini %s: порожня відповідь", modelName)
	}
	var text strings.Builder
	for _, part := range geminiResp.Candidates[0].Content.Parts {
		if !part.Thought {
			text.WriteString(part.Text)
		}
	}
	result, err := parseCrashResult(text.String())
	if err != nil {
		return model.AIResult{}, fmt.Errorf("Gemini %s: %w", modelName, err)
	}
	return result, nil
}

// stripMarkdownFence прибирає ```json ...
func stripMarkdownFence(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		if idx := strings.Index(text, "\n"); idx >= 0 {
			text = text[idx+1:]
		}
		text = strings.TrimSuffix(text, "```")
	}
	return strings.TrimSpace(text)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
