package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/auth"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/shaurmaid"
)

// Підключення Google Диска — окреме від входу в Шаурму: копії можна тримати на будь-якому акаунті.

const (
	driveScope  = "https://www.googleapis.com/auth/drive.file"
	revokeURL   = "https://oauth2.googleapis.com/revoke"
	cloudFolder = "cloud"
)

// CloudAccount — підключений Google-акаунт.
type CloudAccount struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type storedCloudAccount struct {
	CloudAccount
	Refresh string `json:"refresh"` // запечатаний засобами ОС
}

type cloudAccountsFile struct {
	Active   string               `json:"active"`
	LimitKBs int64                `json:"limitKBs,omitempty"`
	LastGC   map[string]time.Time `json:"lastGc,omitempty"`
	Accounts []storedCloudAccount `json:"accounts"`
}

type cloudToken struct {
	access string
	until  time.Time
}

var cloudState struct {
	mu      sync.Mutex // файл акаунтів
	tokens  sync.Map   // accountID -> cloudToken
	repoMu  sync.Mutex
	repos   map[string]*cloud.Repo
	connect context.CancelFunc
}

func (a *App) cloudDir() string { return filepath.Join(a.cfg.Dir(), cloudFolder) }

func (a *App) loadCloudAccounts() cloudAccountsFile {
	var f cloudAccountsFile
	if data, err := os.ReadFile(filepath.Join(a.cloudDir(), "accounts.json")); err == nil {
		_ = json.Unmarshal(data, &f)
	}
	return f
}

func (a *App) updateCloudAccounts(change func(*cloudAccountsFile)) error {
	cloudState.mu.Lock()
	defer cloudState.mu.Unlock()
	f := a.loadCloudAccounts()
	change(&f)
	if err := os.MkdirAll(a.cloudDir(), 0o700); err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(filepath.Join(a.cloudDir(), "accounts.json"), f)
}

func (a *App) cloudSealer() (*shaurmaid.Sealer, error) {
	return shaurmaid.NewSealer(a.cloudDir(), shaurmaid.NewHWIDGenerator())
}

// CloudConnect відкриває браузер і підключає Google-акаунт.
func (a *App) CloudConnect() (CloudAccount, error) {
	p, err := oidcProviderFor("google")
	if err != nil {
		return CloudAccount{}, errors.New("у цій збірці лаунчера Google Диск не налаштовано")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cloudState.mu.Lock()
	if cloudState.connect != nil {
		cloudState.connect()
	}
	cloudState.connect = cancel
	cloudState.mu.Unlock()

	redirect := auth.CallbackRedirectURI()
	state, verifier := randURL(24), randURL(48)
	challenge := sha256.Sum256([]byte(verifier))
	sess, err := auth.Callback.Begin(state, "google")
	if err != nil {
		return CloudAccount{}, err
	}
	sess.ForStorage()
	fail := func(msg string) (CloudAccount, error) {
		sess.Finish(auth.Outcome{Phase: "error", Provider: "google", Message: msg})
		return CloudAccount{}, errors.New(msg)
	}
	a.OpenExternal(p.authURL + "?" + url.Values{
		"client_id": {p.clientID}, "response_type": {"code"}, "redirect_uri": {redirect},
		"scope": {"openid email " + driveScope}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
		"access_type": {"offline"}, "prompt": {"consent select_account"},
	}.Encode())

	var code string
	select {
	case r := <-sess.Result():
		if r.Err != nil {
			sess.Close()
			return CloudAccount{}, errors.New("підключення скасовано")
		}
		code = r.Code
	case <-ctx.Done():
		sess.Close()
		return CloudAccount{}, errors.New("підключення скасовано")
	}
	form := url.Values{"client_id": {p.clientID}, "grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {redirect}, "code_verifier": {verifier}}
	if p.secret != "" {
		form.Set("client_secret", p.secret)
	}
	res, err := postToken(ctx, p.tokenURL, form)
	if err != nil {
		return fail("Google не підтвердив підключення")
	}
	if !slices.Contains(strings.Fields(res.Scope), driveScope) {
		return fail("без дозволу на файли Диска копії неможливі")
	}
	var claims struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
	}
	// id_token прийшов напряму з token endpoint по TLS — підпис тут не перевіряємо.
	if parts := strings.Split(res.IDToken, "."); len(parts) == 3 {
		if data, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			_ = json.Unmarshal(data, &claims)
		}
	}
	if claims.Sub == "" || res.Refresh == "" {
		return fail("Google не повернув дані акаунта")
	}
	sealer, err := a.cloudSealer()
	if err != nil {
		return fail("не вдалося захистити токен")
	}
	sealed, err := sealer.Seal(res.Refresh)
	if err != nil {
		return fail("не вдалося захистити токен")
	}
	acc := CloudAccount{ID: "g-" + cloud.HashBytes([]byte(claims.Sub))[:12], Email: claims.Email}
	err = a.updateCloudAccounts(func(f *cloudAccountsFile) {
		f.Accounts = slices.DeleteFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == acc.ID })
		f.Accounts = append(f.Accounts, storedCloudAccount{CloudAccount: acc, Refresh: sealed})
		f.Active = acc.ID
	})
	if err != nil {
		return fail("не вдалося зберегти акаунт")
	}
	cloudState.tokens.Store(acc.ID, cloudToken{res.Access, time.Now().Add(time.Duration(res.ExpiresIn-60) * time.Second)})
	a.forgetRepo(acc.ID)
	sess.Finish(auth.Outcome{Phase: "done", Provider: "google", Nickname: acc.Email})
	a.emit("cloud:changed", nil)
	return acc, nil
}

// CloudCancelConnect перериває очікування браузера.
func (a *App) CloudCancelConnect() {
	cloudState.mu.Lock()
	defer cloudState.mu.Unlock()
	if cloudState.connect != nil {
		cloudState.connect()
	}
}

type tokenResponse struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	IDToken   string `json:"id_token"`
	Scope     string `json:"scope"`
	ExpiresIn int    `json:"expires_in"`
	Error     string `json:"error"`
}

func postToken(ctx context.Context, endpoint string, form url.Values) (tokenResponse, error) {
	var out tokenResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if out.Error == "invalid_grant" {
		return out, cloud.ErrRevoked
	}
	if err == nil && (resp.StatusCode != http.StatusOK || out.Access == "") {
		err = errors.New("token endpoint: " + resp.Status)
	}
	return out, err
}

func (a *App) cloudTokenSource(accountID string) cloud.TokenSource {
	return func(ctx context.Context, force bool) (string, error) {
		if v, ok := cloudState.tokens.Load(accountID); ok && !force && time.Now().Before(v.(cloudToken).until) {
			return v.(cloudToken).access, nil
		}
		p, err := oidcProviderFor("google")
		if err != nil {
			return "", err
		}
		f := a.loadCloudAccounts()
		i := slices.IndexFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == accountID })
		if i < 0 {
			return "", cloud.ErrRevoked
		}
		sealer, err := a.cloudSealer()
		if err != nil {
			return "", err
		}
		refresh, err := sealer.Open(f.Accounts[i].Refresh)
		if err != nil {
			return "", cloud.ErrRevoked
		}
		form := url.Values{"client_id": {p.clientID}, "grant_type": {"refresh_token"}, "refresh_token": {refresh}}
		if p.secret != "" {
			form.Set("client_secret", p.secret)
		}
		res, err := postToken(ctx, p.tokenURL, form)
		if err != nil {
			return "", err
		}
		cloudState.tokens.Store(accountID, cloudToken{res.Access, time.Now().Add(time.Duration(res.ExpiresIn-60) * time.Second)})
		return res.Access, nil
	}
}

func (a *App) forgetRepo(accountID string) {
	cloudState.repoMu.Lock()
	defer cloudState.repoMu.Unlock()
	delete(cloudState.repos, accountID)
}

// cloudDrive підмінюється в тестах.
var cloudDrive = func(a *App, accountID string) cloud.Drive {
	g := cloud.NewGDrive(a.cloudTokenSource(accountID), &http.Client{Timeout: 10 * time.Minute},
		filepath.Join(a.cloudDir(), "journal-"+accountID+".json"))
	g.LimitBytes = a.loadCloudAccounts().LimitKBs << 10
	return g
}

// cloudRepo — відкрите сховище акаунта; "" — активний.
func (a *App) cloudRepo(ctx context.Context, accountID string) (*cloud.Repo, string, error) {
	f := a.loadCloudAccounts()
	if accountID == "" {
		accountID = f.Active
	}
	if !slices.ContainsFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == accountID }) {
		return nil, "", errors.New("спершу підключіть Google Диск")
	}
	cloudState.repoMu.Lock()
	defer cloudState.repoMu.Unlock()
	if r := cloudState.repos[accountID]; r != nil {
		return r, accountID, nil
	}
	r, err := cloud.Open(ctx, cloudDrive(a, accountID), filepath.Join(a.cloudDir(), "cache", accountID))
	if err != nil {
		return nil, "", err
	}
	if cloudState.repos == nil {
		cloudState.repos = map[string]*cloud.Repo{}
	}
	cloudState.repos[accountID] = r
	return r, accountID, nil
}

// CloudDisconnect відкликає доступ і стирає токени; копії на Диску лишаються.
func (a *App) CloudDisconnect(accountID string) error {
	f := a.loadCloudAccounts()
	if i := slices.IndexFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == accountID }); i >= 0 {
		if sealer, err := a.cloudSealer(); err == nil {
			if refresh, err := sealer.Open(f.Accounts[i].Refresh); err == nil {
				client := &http.Client{Timeout: 10 * time.Second}
				if resp, err := client.PostForm(revokeURL, url.Values{"token": {refresh}}); err == nil {
					_ = resp.Body.Close()
				}
			}
		}
	}
	cloudState.tokens.Delete(accountID)
	a.forgetRepo(accountID)
	_ = os.RemoveAll(filepath.Join(a.cloudDir(), "cache", accountID))
	_ = os.Remove(filepath.Join(a.cloudDir(), "journal-"+accountID+".json"))
	err := a.updateCloudAccounts(func(f *cloudAccountsFile) {
		f.Accounts = slices.DeleteFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == accountID })
		if f.Active == accountID {
			f.Active = ""
			if len(f.Accounts) > 0 {
				f.Active = f.Accounts[0].ID
			}
		}
	})
	a.emit("cloud:changed", nil)
	return err
}

// CloudSetAccount — який акаунт показувати.
func (a *App) CloudSetAccount(accountID string) error {
	return a.updateCloudAccounts(func(f *cloudAccountsFile) {
		if slices.ContainsFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == accountID }) {
			f.Active = accountID
		}
	})
}

// CloudSetSpeedLimit — обмеження заливки, КБ/с; 0 — без обмеження.
func (a *App) CloudSetSpeedLimit(kbs int64) error {
	err := a.updateCloudAccounts(func(f *cloudAccountsFile) { f.LimitKBs = max(kbs, 0) })
	cloudState.repoMu.Lock()
	cloudState.repos = nil
	cloudState.repoMu.Unlock()
	return err
}

// CloudStatusView — стан хмари для налаштувань.
type CloudStatusView struct {
	Configured bool           `json:"configured"`
	Accounts   []CloudAccount `json:"accounts"`
	Active     string         `json:"active"`
	LimitKBs   int64          `json:"limitKBs"`
}

// CloudStatus — без мережі.
func (a *App) CloudStatus() CloudStatusView {
	f := a.loadCloudAccounts()
	_, err := oidcProviderFor("google")
	v := CloudStatusView{Configured: err == nil, Accounts: []CloudAccount{}, Active: f.Active, LimitKBs: f.LimitKBs}
	for _, x := range f.Accounts {
		v.Accounts = append(v.Accounts, x.CloudAccount)
	}
	return v
}

// CloudQuotaView — місце на Диску.
type CloudQuotaView struct {
	Limit int64 `json:"limit"`
	Used  int64 `json:"used"`
}

// CloudQuota читає місце на Диску.
func (a *App) CloudQuota(accountID string) (CloudQuotaView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return CloudQuotaView{}, cloudErr(err)
	}
	q, err := r.Quota(ctx)
	return CloudQuotaView{Limit: q.Limit, Used: q.Used}, cloudErr(err)
}

// CloudUsageView — заповнення Диска і скільки з цього наше.
type CloudUsageView struct {
	Limit int64            `json:"limit"`
	Used  int64            `json:"used"`
	Ours  int64            `json:"ours"`
	Items []CloudUsageItem `json:"items"`
}

type CloudUsageItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Bytes int64  `json:"bytes"`
}

func (a *App) CloudUsage(accountID string) (CloudUsageView, error) {
	view := CloudUsageView{Items: []CloudUsageItem{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return view, cloudErr(err)
	}
	q, err := r.Quota(ctx)
	if err != nil {
		return view, cloudErr(err)
	}
	view.Limit, view.Used = q.Limit, q.Used
	ours, builds, err := r.Usage(ctx)
	if err != nil {
		return view, cloudErr(err)
	}
	view.Ours = ours
	for _, b := range builds {
		view.Items = append(view.Items, CloudUsageItem{ID: b.ID, Name: b.Name, Kind: b.Kind, Bytes: b.Stored})
	}
	slices.SortStableFunc(view.Items, func(x, y CloudUsageItem) int { return cmp.Compare(y.Bytes, x.Bytes) })
	return view, nil
}
