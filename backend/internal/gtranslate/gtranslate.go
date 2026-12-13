// Package gtranslate translates text with Google Translate's free web endpoint (no key, no account).
//
// Markdown and HTML survive the trip: code, URLs, images and tags are swapped for numbered markers before
// translation and put back afterwards, so only human-readable text reaches the translator.
package gtranslate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	endpoint = "https://translate.googleapis.com/translate_a/single"
	// The endpoint rejects long requests; paragraphs are packed into chunks below this size.
	maxChunk    = 4000
	parallelism = 3
)

var client = &http.Client{Timeout: 25 * time.Second}

// Text translates plain text into lang ("uk", "en", …); the source language is detected.
func Text(ctx context.Context, text, lang string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return text, nil
	}
	form := url.Values{"q": {text}}
	u := endpoint + "?" + url.Values{
		"client": {"gtx"}, "sl": {"auto"}, "tl": {lang}, "dt": {"t"}, "ie": {"UTF-8"}, "oe": {"UTF-8"},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Google Translate: HTTP %d", resp.StatusCode)
	}
	return parse(body)
}

// parse reads [[["translated","original",…],…],…].
func parse(body []byte) (string, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil || len(raw) == 0 {
		return "", fmt.Errorf("Google Translate: unexpected response")
	}
	var segments [][]any
	if err := json.Unmarshal(raw[0], &segments); err != nil {
		return "", fmt.Errorf("Google Translate: unexpected response")
	}
	var b strings.Builder
	for _, seg := range segments {
		if len(seg) > 0 {
			if s, ok := seg[0].(string); ok {
				b.WriteString(s)
			}
		}
	}
	return b.String(), nil
}

var (
	fencedRe = regexp.MustCompile("(?s)```.*?```|~~~.*?~~~")
	// Images, link targets, inline code, HTML tags/comments, bare URLs and HTML entities stay as they are.
	protectRe = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)|\]\([^)]*\)|` + "`[^`\n]+`" + `|<!--.*?-->|</?[a-zA-Z][^>]*>|https?://[^\s)<>"']+|&[a-zA-Z#0-9]+;`)
	markerRe  = regexp.MustCompile(`⟦\s*(\d+)\s*⟧`)
	// Fixes the translator's habit of padding markdown markers with spaces.
	boldRe = regexp.MustCompile(`\*\*\s+([^*\n]+?)\s+\*\*`)
)

// Markdown translates a markdown/HTML document, keeping its markup intact.
func Markdown(ctx context.Context, doc, lang string) (string, error) {
	if strings.TrimSpace(doc) == "" {
		return doc, nil
	}
	var kept []string
	protect := func(m string) string {
		kept = append(kept, m)
		return "⟦" + strconv.Itoa(len(kept)-1) + "⟧"
	}
	text := fencedRe.ReplaceAllStringFunc(doc, protect)
	text = protectRe.ReplaceAllStringFunc(text, func(m string) string {
		if strings.HasPrefix(m, "](") {
			return "]" + protect(m[1:])
		}
		return protect(m)
	})

	chunks := split(text)
	out := make([]string, len(chunks))
	errs := make([]error, len(chunks))
	sem := make(chan struct{}, parallelism)
	var wg sync.WaitGroup
	for i, c := range chunks {
		if strings.TrimSpace(markerRe.ReplaceAllString(c, "")) == "" {
			out[i] = c
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, c string) {
			defer wg.Done()
			defer func() { <-sem }()
			out[i], errs[i] = Text(ctx, c, lang)
		}(i, c)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return "", err
		}
	}

	res := strings.Join(out, "")
	res = markerRe.ReplaceAllStringFunc(res, func(m string) string {
		n, err := strconv.Atoi(markerRe.FindStringSubmatch(m)[1])
		if err != nil || n < 0 || n >= len(kept) {
			return m
		}
		return kept[n]
	})
	res = strings.ReplaceAll(res, "] (", "](")
	res = boldRe.ReplaceAllString(res, "**$1**")
	return res, nil
}

// split packs paragraphs into chunks under maxChunk, keeping the blank lines between them.
func split(text string) []string {
	if len(text) <= maxChunk {
		return []string{text}
	}
	var chunks []string
	var cur strings.Builder
	for _, para := range strings.SplitAfter(text, "\n\n") {
		for len(para) > maxChunk {
			cut := strings.LastIndex(para[:maxChunk], "\n")
			if cut <= 0 {
				cut = strings.LastIndex(para[:maxChunk], " ")
			}
			if cut <= 0 {
				cut = maxChunk
				for cut > 0 && !utf8.RuneStart(para[cut]) {
					cut--
				}
			}
			if cur.Len() > 0 {
				chunks = append(chunks, cur.String())
				cur.Reset()
			}
			chunks = append(chunks, para[:cut])
			para = para[cut:]
		}
		if cur.Len()+len(para) > maxChunk && cur.Len() > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		cur.WriteString(para)
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}
	return chunks
}
