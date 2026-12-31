package cloud

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

const (
	folderMime = "application/vnd.google-apps.folder"
	// chunkSize кратний 256 КіБ, як вимагає Drive.
	chunkSize = 8 << 20
)

// TokenSource видає дійсний access-токен; force — попередній відхилено.
type TokenSource func(ctx context.Context, force bool) (string, error)

// GDrive — Google Drive API v3 без SDK.
type GDrive struct {
	Token  TokenSource
	Client *http.Client
	// API і UploadAPI замінюються в тестах.
	API, UploadAPI string
	// Journal — файл з адресами незавершених заливок (продовжуються після перезапуску).
	Journal string
	// LimitBytes — обмеження швидкості заливки, байт/с; 0 — без обмеження.
	LimitBytes int64
	// Backoff — перша затримка повтору (типово 1 с).
	Backoff time.Duration

	mu sync.Mutex
}

// NewGDrive — клієнт зі стандартними адресами.
func NewGDrive(token TokenSource, client *http.Client, journal string) *GDrive {
	return &GDrive{Token: token, Client: client, Journal: journal,
		API: "https://www.googleapis.com/drive/v3", UploadAPI: "https://www.googleapis.com/upload/drive/v3"}
}

type driveFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Size     string `json:"size"`
	Modified string `json:"modifiedTime"`
}

func (f driveFile) object() Object {
	size, _ := strconv.ParseInt(f.Size, 10, 64)
	when, _ := time.Parse(time.RFC3339, f.Modified)
	return Object{ID: f.ID, Name: f.Name, Size: size, Modified: when}
}

type request struct {
	method, url string
	body        []byte
	header      map[string]string
}

// do виконує запит з токеном, повторюючи 401 (раз), 429, 5xx і обмеження частоти.
func (g *GDrive) do(ctx context.Context, r request) (*http.Response, error) {
	delay := g.Backoff
	if delay <= 0 {
		delay = time.Second
	}
	refreshed := false
	for attempt := 0; ; attempt++ {
		token, err := g.Token(ctx, false)
		if err != nil {
			return nil, err
		}
		var body io.Reader
		if r.body != nil {
			body = bytes.NewReader(r.body)
			if g.LimitBytes > 0 && len(r.body) > 64<<10 {
				body = &throttled{ctx: ctx, r: body, rate: g.LimitBytes, start: time.Now()}
			}
		}
		req, err := http.NewRequestWithContext(ctx, r.method, r.url, body)
		if err != nil {
			return nil, err
		}
		req.ContentLength = int64(len(r.body))
		req.Header.Set("Authorization", "Bearer "+token)
		for k, v := range r.header {
			req.Header.Set(k, v)
		}
		resp, err := g.Client.Do(req)
		retry := false
		switch {
		case err != nil:
			if ctx.Err() != nil || attempt >= 4 {
				return nil, err
			}
			retry = true
		case resp.StatusCode < 400:
			return resp, nil
		default:
			data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			_ = resp.Body.Close()
			reason := string(data)
			switch {
			case resp.StatusCode == http.StatusUnauthorized && !refreshed:
				refreshed = true
				if _, err := g.Token(ctx, true); err != nil {
					return nil, err
				}
				continue
			case resp.StatusCode == http.StatusUnauthorized:
				return nil, ErrRevoked
			case strings.Contains(reason, "storageQuotaExceeded"):
				return nil, ErrQuota
			case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
				return nil, ErrNotFound
			case resp.StatusCode == 429 || resp.StatusCode >= 500 || strings.Contains(reason, "ateLimitExceeded"):
				retry = attempt < 7
			}
			if !retry {
				return nil, fmt.Errorf("google drive: HTTP %d", resp.StatusCode)
			}
		}
		wait := min(delay<<attempt, 64*time.Second) + rand.N(delay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (g *GDrive) json(ctx context.Context, r request, out any) error {
	resp, err := g.do(ctx, r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

// List — усі файли теки (посторінково).
func (g *GDrive) List(ctx context.Context, parent string) ([]Object, error) {
	var out []Object
	page := ""
	for {
		q := url.Values{
			"q":        {fmt.Sprintf("'%s' in parents and trashed = false", parent)},
			"fields":   {"nextPageToken,files(id,name,size,modifiedTime)"},
			"pageSize": {"1000"},
		}
		if page != "" {
			q.Set("pageToken", page)
		}
		var res struct {
			Next  string      `json:"nextPageToken"`
			Files []driveFile `json:"files"`
		}
		if err := g.json(ctx, request{method: "GET", url: g.API + "/files?" + q.Encode()}, &res); err != nil {
			return nil, err
		}
		for _, f := range res.Files {
			out = append(out, f.object())
		}
		if page = res.Next; page == "" {
			return out, nil
		}
	}
}

// Mkdir створює теку.
func (g *GDrive) Mkdir(ctx context.Context, parent, name string) (string, error) {
	body, _ := json.Marshal(map[string]any{"name": name, "mimeType": folderMime, "parents": []string{parent}})
	var f driveFile
	err := g.json(ctx, request{method: "POST", url: g.API + "/files?fields=id", body: body,
		header: map[string]string{"Content-Type": "application/json"}}, &f)
	return f.ID, err
}

// Upload — відновлювана заливка шматками.
func (g *GDrive) Upload(ctx context.Context, parent, name, id string, data io.ReaderAt, size int64) (Object, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(data, 0, size)); err != nil {
		return Object{}, err
	}
	key := parent + "/" + name + "/" + id + "/" + hex.EncodeToString(h.Sum(nil))
	session, offset := g.session(key), int64(0)
	if session != "" {
		done, at, err := g.status(ctx, session, size)
		switch {
		case err != nil:
			session = ""
		case done != nil:
			g.setSession(key, "")
			return *done, nil
		default:
			offset = at
		}
	}
	if session == "" {
		meta := map[string]any{"name": name}
		method, target := "POST", g.UploadAPI+"/files"
		if id == "" {
			meta["parents"] = []string{parent}
		} else {
			method, target = "PATCH", target+"/"+url.PathEscape(id)
		}
		body, _ := json.Marshal(meta)
		resp, err := g.do(ctx, request{method: method, url: target + "?uploadType=resumable&fields=id,name,size,modifiedTime",
			body: body, header: map[string]string{"Content-Type": "application/json; charset=UTF-8"}})
		if err != nil {
			return Object{}, err
		}
		_ = resp.Body.Close()
		if session = resp.Header.Get("Location"); session == "" {
			return Object{}, fmt.Errorf("google drive: немає адреси заливки")
		}
		g.setSession(key, session)
	}
	buf := make([]byte, min(size, chunkSize))
	for {
		n := min(size-offset, chunkSize)
		if _, err := data.ReadAt(buf[:n], offset); err != nil && err != io.EOF {
			return Object{}, err
		}
		rng := fmt.Sprintf("bytes %d-%d/%d", offset, offset+n-1, size)
		if size == 0 {
			rng = "bytes */0"
		}
		resp, err := g.do(ctx, request{method: "PUT", url: session, body: buf[:n], header: map[string]string{"Content-Range": rng}})
		if err != nil {
			return Object{}, err
		}
		done, at, err := uploadState(resp)
		if err != nil {
			return Object{}, err
		}
		if done != nil {
			g.setSession(key, "")
			return *done, nil
		}
		if at <= offset {
			return Object{}, fmt.Errorf("google drive: заливка не просувається")
		}
		offset = at
	}
}

func (g *GDrive) status(ctx context.Context, session string, size int64) (*Object, int64, error) {
	resp, err := g.do(ctx, request{method: "PUT", url: session, header: map[string]string{"Content-Range": fmt.Sprintf("bytes */%d", size)}})
	if err != nil {
		return nil, 0, err
	}
	return uploadState(resp)
}

// uploadState — 308 несе прийняті байти, 200/201 — готовий файл.
func uploadState(resp *http.Response) (*Object, int64, error) {
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPermanentRedirect {
		_, last, ok := strings.Cut(resp.Header.Get("Range"), "-")
		if !ok {
			return nil, 0, nil
		}
		n, err := strconv.ParseInt(last, 10, 64)
		return nil, n + 1, err
	}
	var f driveFile
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&f); err != nil {
		return nil, 0, err
	}
	o := f.object()
	return &o, 0, nil
}

func (g *GDrive) journal() map[string]string {
	m := map[string]string{}
	if data, err := os.ReadFile(g.Journal); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

func (g *GDrive) session(key string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.journal()[key]
}

func (g *GDrive) setSession(key, session string) {
	if g.Journal == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	m := g.journal()
	if session == "" {
		delete(m, key)
	} else {
		m[key] = session
	}
	_ = atomicfile.WriteJSONAtomic(g.Journal, m)
}

// Download читає діапазон файлу.
func (g *GDrive) Download(ctx context.Context, id string, offset, length int64) (io.ReadCloser, error) {
	header := map[string]string{}
	switch {
	case length >= 0:
		header["Range"] = fmt.Sprintf("bytes=%d-%d", offset, offset+length-1)
	case offset > 0:
		header["Range"] = fmt.Sprintf("bytes=%d-", offset)
	}
	resp, err := g.do(ctx, request{method: "GET", url: g.API + "/files/" + url.PathEscape(id) + "?alt=media", header: header})
	if err != nil {
		return nil, err
	}
	if len(header) > 0 && resp.StatusCode != http.StatusPartialContent {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("google drive: сервер не віддав частину файлу")
	}
	return resp.Body, nil
}

// Trash переносить файл у кошик Диска (30 днів на відновлення).
func (g *GDrive) Trash(ctx context.Context, id string) error {
	return g.json(ctx, request{method: "PATCH", url: g.API + "/files/" + url.PathEscape(id), body: []byte(`{"trashed":true}`),
		header: map[string]string{"Content-Type": "application/json"}}, nil)
}

// Delete видаляє файл назавжди: відновити його з кошика не можна.
func (g *GDrive) Delete(ctx context.Context, id string) error {
	return g.json(ctx, request{method: "DELETE", url: g.API + "/files/" + url.PathEscape(id)}, nil)
}

// Quota — місце на Диску.
func (g *GDrive) Quota(ctx context.Context) (Quota, error) {
	var res struct {
		Q struct {
			Limit string `json:"limit"`
			Usage string `json:"usage"`
		} `json:"storageQuota"`
	}
	if err := g.json(ctx, request{method: "GET", url: g.API + "/about?fields=storageQuota"}, &res); err != nil {
		return Quota{}, err
	}
	var q Quota
	q.Limit, _ = strconv.ParseInt(res.Q.Limit, 10, 64)
	q.Used, _ = strconv.ParseInt(res.Q.Usage, 10, 64)
	return q, nil
}

type throttled struct {
	ctx   context.Context
	r     io.Reader
	rate  int64
	n     int64
	start time.Time
}

func (t *throttled) Read(p []byte) (int, error) {
	if len(p) > 32<<10 {
		p = p[:32<<10]
	}
	n, err := t.r.Read(p)
	t.n += int64(n)
	if wait := time.Duration(float64(t.n)/float64(t.rate)*float64(time.Second)) - time.Since(t.start); wait > 0 {
		select {
		case <-t.ctx.Done():
			return n, t.ctx.Err()
		case <-time.After(wait):
		}
	}
	return n, err
}
