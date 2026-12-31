package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/creds"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/neterr"
	"shaurma-launcher-backend/internal/nodes"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/auth"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/outage"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/shaurmaid"
	"shaurma-launcher-backend/internal/social"
	"shaurma-launcher-backend/internal/update"
)

var (
	shaurmaMgrMu   sync.Mutex
	shaurmaMgr     *shaurmaid.Manager
	shaurmaHW      = shaurmaid.NewHWIDGenerator()

	shaurmaPendingMu sync.Mutex
	shaurmaPending   *shaurmaid.Pending
)

// shaurmaHWID — апаратний хеш цього ПК ("" — не вдалося обчислити).
func shaurmaHWID() string {
	h, err := shaurmaHW.HWID()
	if err != nil {
		return ""
	}
	return h
}

// vpsTransport — shaurmaid.Transport поверх пулу VPS-вузлів лаунчера.
type vpsTransport struct{}

func (vpsTransport) Do(ctx context.Context, method, path string, headers map[string]string, body []byte) (int, []byte, error) {
	bearer := strings.TrimPrefix(headers["Authorization"], "Bearer ")
	resp, err := vpsPool().Do(nodeKeyFor(path, bearer), func(base string) (*http.Request, error) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
		creds.Apply(req.Header, update.Token())
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return req, nil
	})
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, b, err
}

// shaurmaManager — менеджер комірок (ключі лежать у захищеному сховищі ОС: DPAPI на Windows).
// Невдалу ініціалізацію сховища не запам'ятовуємо: наступний виклик спробує ще раз, інакше разовий збій
// (зайнятий файл, DPAPI) до перезапуску лаунчера виглядав би як «акаунта Шаурми немає».
func (a *App) shaurmaManager() *shaurmaid.Manager {
	shaurmaMgrMu.Lock()
	defer shaurmaMgrMu.Unlock()
	if shaurmaMgr != nil {
		return shaurmaMgr
	}
	st, err := shaurmaid.NewSecureStorage(filepath.Join(a.cfg.Dir(), ".shaurma", "vault"), shaurmaHW)
	failed := err != nil
	if failed {
		st = deadStorage{}
	}
	mgr := shaurmaid.NewManager(shaurmaid.Config{
		HWID: shaurmaHW, Crypto: shaurmaid.NewCrypto(), Storage: st, Transport: vpsTransport{},
		ClientVersion: appVersion, OSName: shaurmaOSName(), DeviceName: shaurmaDeviceName,
	})
	if !failed {
		shaurmaMgr = mgr
	}
	return mgr
}

type deadStorage struct{}

func (deadStorage) Put(string, []byte) error {
	return errors.New("захищене сховище недоступне")
}
func (deadStorage) Get(string) ([]byte, error) { return nil, shaurmaid.ErrStorageUnavailable }
func (deadStorage) Delete(string) error        { return nil }

func (a *App) shaurmaCell(launcherID string) (*shaurmaid.Cell, bool) {
	if launcherID == "" {
		return nil, false
	}
	return a.shaurmaManager().Cell(launcherID)
}

// shaurmaRequest — запит до VPS від імені комірки лаунчер-акаунта: JWT + HWID.
func (a *App) shaurmaRequest(launcherID, method, path string, body []byte) (*http.Response, error) {
	hwid := shaurmaHWID()
	if hwid == "" {
		return nil, social.ErrNoHWID
	}
	do := func(token string) (*http.Response, error) {
		return vpsPool().Do(nodeKeyFor(path, token), func(base string) (*http.Request, error) {
			var rd io.Reader
			if body != nil {
				rd = bytes.NewReader(body)
			}
			req, err := http.NewRequest(method, base+path, rd)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
			creds.Apply(req.Header, update.Token())
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Shaurma-HWID", hwid)
			if body != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			return req, nil
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sess, err := a.shaurmaManager().Session(ctx, launcherID)
	if err != nil {
		return nil, shaurmaSessionErr(err)
	}
	resp, err := do(sess.AccessToken)
	if err != nil {
		return nil, requestFailure(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}
	resp.Body.Close()
	a.shaurmaManager().Invalidate(launcherID)
	sess, err = a.shaurmaManager().Session(ctx, launcherID)
	if err != nil {
		return nil, shaurmaSessionErr(err)
	}
	resp, err = do(sess.AccessToken)
	if err != nil {
		return nil, requestFailure(err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		// Токен щойно виданий сервером, а він знову 401: це збій сервера (напр. немає доступу до БД), а не вихід з акаунта.
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if strings.Contains(string(raw), "device_revoked") {
			return nil, social.ErrDeviceRevoked
		}
		return nil, social.ErrServerRejected
	}
	return resp, nil
}

func shaurmaSessionErr(err error) error {
	var local *shaurmaid.LocalError
	if errors.As(err, &local) {
		return requestFailure(err)
	}
	switch {
	case errors.Is(err, shaurmaid.ErrDeviceRevoked):
		return social.ErrDeviceRevoked
	case errors.Is(err, shaurmaid.ErrClockSkew):
		return social.ErrClockSkew
	case errors.Is(err, shaurmaid.ErrNoCell):
		return social.ErrNotLoggedIn
	case errors.Is(err, shaurmaid.ErrStorageUnavailable):
		return social.ErrStorageUnavailable
	case errors.Is(err, shaurmaid.ErrGone):
		// Локальний акаунт є і підпис валідний, а сервер відповів 401 — проблема на боці сервера.
		return social.ErrServerRejected
	case errors.Is(err, shaurmaid.ErrWrongDevice):
		return social.ErrWrongDevice
	}
	var refusal *shaurmaid.APIError
	if !errors.As(err, &refusal) {
		return requestFailure(err)
	}
	if code, failed := serverOutage(refusal); failed {
		return social.OutageError(code)
	}
	if refusal.Code == "account_disabled" {
		return &social.APIError{Status: refusal.Status, Code: refusal.Code}
	}
	if refusal.Status == http.StatusTooManyRequests {
		return &social.APIError{Status: refusal.Status, Code: "rate_limited"}
	}
	return &social.APIError{Status: refusal.Status, Code: "unknown"}
}

const accountDisabledText = "Акаунт Шаурми заблоковано."

// launcherIssues — збої самого лаунчера: що саме не вийшло, без шляхів, ключів та інших даних гравця.
var launcherIssues = map[string]string{
	"launcher_storage_write":   "Помилка лаунчера: не вдалося записати акаунт на диск.",
	"launcher_storage_corrupt": "Помилка лаунчера: файл збереженого акаунта пошкоджений. Увійдіть знову.",
	"launcher_hwid":            "Помилка лаунчера: не вдалося визначити цей ПК.",
	"launcher_key":             "Помилка лаунчера: не вдалося підписати вхід ключем акаунта.",
	"launcher_response":        "Помилка лаунчера: не вдалося прочитати відповідь сервера.",
	"launcher_internal":        "Внутрішня помилка лаунчера під час роботи з акаунтом. Подробиці в журналі лаунчера.",
}

// requestFailure відрізняє збій зв'язку від збою самого лаунчера.
func requestFailure(err error) error {
	var (
		local    *shaurmaid.LocalError
		sent     *url.Error
		syntax   *json.SyntaxError
		mismatch *json.UnmarshalTypeError
	)
	code := "launcher_internal"
	switch {
	case errors.As(err, &local):
		code = "launcher_" + local.Part
	case errors.As(err, &syntax), errors.As(err, &mismatch):
		code = "launcher_response"
	case errors.As(err, &sent), errors.Is(err, nodes.ErrNoNodes), errors.Is(err, context.Canceled), neterr.IsNetwork(err):
		return social.OutageError(outage.OfRequest(err))
	}
	launchlog.Warn("АКАУНТ", "%s: %v", code, err)
	return errors.New("social:" + code)
}

// shaurmaIssueText пояснює гравцеві, чому запит від його акаунта не виконано, без подробиць сервера.
func shaurmaIssueText(err error) string {
	code := social.ErrorCode(err)
	switch code {
	case "account_disabled":
		return accountDisabledText
	case "device_revoked":
		return "Цей пристрій вилучено з акаунта. Увійдіть знову."
	case "wrong_device":
		return "Цей акаунт Шаурми прив'язаний до іншого ПК."
	case "clock_skew":
		return "Дата й час на цьому ПК неправильні. Виправте їх і повторіть."
	case "storage_unavailable":
		return "Не вдалося прочитати збережений акаунт на цьому ПК. Перезапустіть лаунчер."
	case "no_hwid":
		return "Не вдалося визначити цей ПК, тому вхід неможливий."
	case "not_logged_in":
		return "Потрібен вхід в акаунт Шаурми."
	case "server_rejected":
		return "Сервер Шаурми не прийняв вхід. Спробуйте пізніше."
	case "rate_limited":
		return "Забагато запитів. Зачекайте трохи."
	}
	if text := launcherIssues[code]; text != "" {
		return text
	}
	if text := outage.Code(code).Text(); text != "" {
		return text
	}
	return "Сервер Шаурми відхилив запит. Спробуйте пізніше."
}

// serverOutage — чи відмовив сервер через власний збій, а не через запит гравця.
func serverOutage(e *shaurmaid.APIError) (outage.Code, bool) {
	body, _ := json.Marshal(map[string]string{"error": e.Code})
	return outage.OfResponse(e.Status, body)
}

func (a *App) shaurmaToken(launcherID string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, err := a.shaurmaManager().Session(ctx, launcherID)
	if err != nil {
		return "", shaurmaSessionErr(err)
	}
	return s.AccessToken, nil
}

// sanitizeIdentityID — ID лаунчер-акаунта придатний для імені теки ("" — ні).
func sanitizeIdentityID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 64 {
		return ""
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return ""
		}
	}
	return id
}

func (a *App) GetShaurmaAccount() ShaurmaAccountInfo {
	acc := a.cfg.ActiveAccount()
	info := ShaurmaAccountInfo{LauncherAccountID: acc.ID, LauncherNick: acc.Username, IsLicensed: acc.IsLicensed}
	if acc.ID == "" {
		info.Reason = "no_launcher_account"
		return info
	}
	if shaurmaHWID() == "" {
		info.Reason = "no_hwid"
		return info
	}
	if _, err := a.shaurmaManager().CellState(acc.ID); errors.Is(err, shaurmaid.ErrStorageUnavailable) {
		info.Reason = "storage_unavailable"
		return info
	}
	if c, ok := a.shaurmaCell(acc.ID); ok {
		info.HasAccount = true
		info.AccountID, info.Nickname = c.AccountID, c.Nickname
		info.Type, info.UUID, info.CreatedAt = c.Type, c.UUID, c.CreatedAt
		info.NickLocked = c.Licensed()
		info.CanUpgrade = acc.IsLicensed && !c.Licensed()
	}
	return info
}

// CreateShaurmaAccount — створити акаунт Шаурми для активного лаунчер-акаунта.
func (a *App) CreateShaurmaAccount(nickname, provider string) error {
	acc := a.cfg.ActiveAccount()
	if acc.ID == "" {
		return errors.New("спершу додайте акаунт у лаунчері")
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		nickname = strings.TrimSpace(acc.Username)
	}
	return a.registerShaurma(acc, nickname, provider)
}

// shaurmaRegisterOpts — тип і UUID акаунта Шаурми з даних акаунта лаунчера.
func (a *App) shaurmaRegisterOpts(acc model.Account, nickname, provider string) shaurmaid.RegisterOpts {
	opts := shaurmaid.RegisterOpts{Nickname: nickname, Provider: provider, Type: shaurmaid.TypeUnlicensed}
	if acc.IsLicensed {
		opts.Type = shaurmaid.TypeLicensed
		opts.UUID = acc.UUID
	}
	return opts
}

// registerShaurma створює акаунт Шаурми для акаунта лаунчера через вхід обраного провайдера.
func (a *App) registerShaurma(acc model.Account, nickname, provider string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	oidcMu.Lock()
	if oidcCancel != nil {
		oidcCancel()
	}
	oidcCancel = cancel
	oidcMu.Unlock()
	defer cancel()

	var sess *auth.Session
	src := func(c context.Context, prov, nonce string) (string, error) {
		tok, s, err := a.oidcIDTokenSession(c, prov, nonce)
		sess = s
		return tok, err
	}
	_, err := a.shaurmaManager().Register(ctx, acc.ID, a.shaurmaRegisterOpts(acc, nickname, provider), src)
	if err != nil {
		uerr := a.shaurmaUserError(err)
		finishSignInPage(sess, SignInResult{}, uerr)
		return uerr
	}
	sess.Finish(auth.Outcome{Phase: "done", Provider: provider, Registered: true,
		Licensed: acc.IsLicensed, Nickname: nickname})
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	return nil
}

func (a *App) registerShaurmaWithToken(acc model.Account, nickname, provider string, p *shaurmaid.Pending, idToken string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	_, err := a.shaurmaManager().RegisterWithToken(ctx, acc.ID, a.shaurmaRegisterOpts(acc, nickname, provider), p, idToken)
	if err != nil {
		return a.shaurmaUserError(err)
	}
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	return nil
}

// shaurmaLoginPrepare — готує комірку й повертає nonce для входу Microsoft.
func (a *App) shaurmaLoginPrepare() string {
	if shaurmaHWID() == "" {
		return ""
	}
	p, err := a.shaurmaManager().Prepare()
	if err != nil {
		return ""
	}
	shaurmaPendingMu.Lock()
	shaurmaPending = p
	shaurmaPendingMu.Unlock()
	return p.Nonce()
}

// takeShaurmaPending — одноразове читання заготовки (вона належить рівно одному входу).
func (a *App) takeShaurmaPending() *shaurmaid.Pending {
	shaurmaPendingMu.Lock()
	p := shaurmaPending
	shaurmaPending = nil
	shaurmaPendingMu.Unlock()
	return p
}

func (a *App) CancelShaurmaLogin() {
	oidcMu.Lock()
	if oidcCancel != nil {
		oidcCancel()
	}
	oidcMu.Unlock()
}

// SetShaurmaNickname — змінити відображуваний нік (ID не змінюється; нік не унікальний).
func (a *App) SetShaurmaNickname(nickname string) error {
	acc := a.cfg.ActiveAccount()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.shaurmaManager().SetNickname(ctx, acc.ID, nickname); err != nil {
		return a.shaurmaUserError(err)
	}
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	return nil
}

// SetShaurmaHandle — змінити @handle (публічний унікальний ідентифікатор для пошуку друзів).
func (a *App) SetShaurmaHandle(handle string) error {
	acc := a.cfg.ActiveAccount()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.shaurmaManager().SetHandle(ctx, acc.ID, handle); err != nil {
		return a.shaurmaUserError(err)
	}
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	return nil
}

// SetShaurmaProfileStyle — зберегти біо (≤ 120 символів) і колір фону профілю (#RRGGBB або "" — стандартний).
func (a *App) SetShaurmaProfileStyle(bio, color string) error {
	cleanBio, ok := social.NormalizeBio(bio)
	if !ok {
		return fmt.Errorf("біо: не більше %d символів", social.MaxBioRunes)
	}
	color = strings.TrimSpace(color)
	if color != "" {
		if color = social.SanitizeColor(color); color == "" {
			return errors.New("колір має бути у форматі #RRGGBB")
		}
	}
	acc := a.cfg.ActiveAccount()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.shaurmaManager().SetProfileStyle(ctx, acc.ID, cleanBio, color); err != nil {
		return a.shaurmaUserError(err)
	}
	a.emit("shaurma-account:changed", "")
	return nil
}

// DeleteShaurmaAccount — видалити акаунт Шаурми активного лаунчер-акаунта (на сервері й локально).
func (a *App) DeleteShaurmaAccount() error {
	acc := a.cfg.ActiveAccount()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.stopSocial()
	if err := a.shaurmaManager().Delete(ctx, acc.ID); err != nil {
		return a.shaurmaUserError(err)
	}
	_ = safedel.RemoveAll(a.socialDirFor(acc.ID))
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	return nil
}

func (a *App) shaurmaUserError(err error) error {
	var ae *shaurmaid.APIError
	var le *oidcLocalError
	var local *shaurmaid.LocalError
	switch {
	case errors.As(err, &local):
		return errors.New(shaurmaIssueText(requestFailure(err)))
	case errors.As(err, &le):
		return errors.New(le.msg)
	case errors.Is(err, shaurmaid.ErrCellExists):
		return errors.New("для цього акаунта вже є акаунт Шаурми")
	case errors.Is(err, shaurmaid.ErrNoNickname):
		return errors.New("нік: 1–16 символів, лише літери, цифри та _")
	case errors.Is(err, shaurmaid.ErrNickLocked):
		return errors.New("нік ліцензійного акаунта береться лише з Mojang — тут його не змінити")
	case errors.Is(err, shaurmaid.ErrBadType):
		return errors.New("не вдалося визначити тип акаунта (перевірте UUID профілю)")
	case errors.Is(err, shaurmaid.ErrWrongDevice):
		return errors.New("цей акаунт Шаурми прив'язаний до іншого комп'ютера")
	case errors.Is(err, shaurmaid.ErrDeviceRevoked):
		return errors.New("цей пристрій вилучено з акаунта. Увійдіть знову — ваші друзі, нік, скіни й чати повернуться")
	case errors.Is(err, shaurmaid.ErrClockSkew):
		return errors.New("годинник на комп'ютері йде неправильно — виправте дату й час")
	case errors.Is(err, context.Canceled):
		return errors.New("вхід скасовано")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("час очікування входу минув")
	case errors.As(err, &ae):
		switch ae.Code {
		case "account_disabled":
			return errors.New(accountDisabledText)
		case "rate_limited":
			return errors.New("забагато спроб — спробуйте пізніше")
		case "hwid_limit", "identity_limit":
			return errors.New("досягнуто ліміт акаунтів Шаурми для цього комп'ютера або входу")
		case "bad_identity":
			return errors.New("не вдалось підтвердити вхід у Google/Microsoft")
		case "nick_taken":
			return errors.New("цей нік уже зайнятий іншим акаунтом Шаурми")
		case "nick_mojang":
			return errors.New("цей нік належить гравцю Minecraft з ліцензією — оберіть інший")
		case "account_exists":
			return errors.New("для цього входу вже є акаунт Шаурми — увійдіть через «Додати акаунт»")
		case "no_account":
			return errors.New("для цього входу ще немає акаунта Шаурми")
		case "cell_exists":
			return errors.New("для цього акаунта вже є акаунт Шаурми")
		case "invalid_nickname":
			return errors.New("нік: 1–16 символів, лише літери, цифри та _")
		case "invalid_handle":
			return errors.New("ідентифікатор: 3–32 символи, лише a–z, 0–9, _ та крапка; без крапки чи _ на краях і без «..» та «__»")
		case "handle_taken":
			return errors.New("цей ідентифікатор уже зайнятий")
		case "handle_reserved":
			return errors.New("цей ідентифікатор зарезервований або недавно звільнений — оберіть інший")
		case "handle_cooldown":
			if ae.RetryAt > 0 {
				return fmt.Errorf("ідентифікатор можна змінити знову %s", time.UnixMilli(ae.RetryAt).Format("02.01.2006"))
			}
			return errors.New("ідентифікатор можна змінювати не частіше разу на 7 днів")
		case "invalid_bio":
			return fmt.Errorf("біо: не більше %d символів, без прихованих і керуючих символів", social.MaxBioRunes)
		case "invalid_color":
			return errors.New("колір має бути у форматі #RRGGBB")
		case "profile_cooldown":
			return errors.New("занадто часто — зачекайте кілька секунд і збережіть ще раз")
		case "nick_locked":
			return errors.New("нік ліцензійного акаунта береться лише з Mojang — тут його не змінити")
		case "bad_type":
			return errors.New("не вдалося визначити тип акаунта (перевірте UUID профілю)")
		case "no_such_profile":
			return errors.New("Mojang не знайшов ліцензійний профіль з таким UUID")
		case "mojang_unavailable":
			return errors.New("сервер Шаурми не зміг звернутись до Mojang для перевірки ліцензії — спробуйте за хвилину")
		case "device_limit":
			return errors.New("в акаунті вже максимум пристроїв — вилучіть один у списку пристроїв")
		case "new_device_rate":
			return errors.New("забагато нових пристроїв за добу — спробуйте завтра або вилучіть зайві")
		case "device_revoked":
			return errors.New("цей пристрій вилучено з акаунта. Увійдіть знову")
		case "stale_request":
			return errors.New("годинник на комп'ютері йде неправильно — виправте дату й час")
		case "replay":
			return errors.New("повторний запит — спробуйте ще раз")
		}
		if code, failed := serverOutage(ae); failed {
			return errors.New(code.Text())
		}
		if ae.Code == "" {
			return fmt.Errorf("сервер відхилив запит (HTTP %d, без коду)", ae.Status)
		}
		return fmt.Errorf("сервер відхилив запит (HTTP %d, %s)", ae.Status, ae.Code)
	}
	return errors.New(shaurmaIssueText(requestFailure(err)))
}

// socialDirFor — тека даних акаунта на цьому ПК.
func (a *App) socialDirFor(launcherID string) string {
	id := sanitizeIdentityID(launcherID)
	if id == "" {
		return ""
	}
	return filepath.Join(a.cfg.Dir(), ".shaurma", "social", "cell-"+id)
}

// socialForgetMS — лаунчер-акаунт видалено з лаунчера.
func (a *App) socialForgetMS(acc model.Account) {
	id := acc.ID
	if id == "" {
		return
	}
	go func() {
		defer crashguard.Recover("socialForgetMS")
		_ = a.shaurmaManager().Forget(id)
		if d := a.socialDirFor(id); d != "" {
			_ = safedel.RemoveAll(d)
		}
	}()
}

// shaurmaAutoCreateEvent — подія "shaurma-account:autocreate" для тостів фронтенду.
type shaurmaAutoCreateEvent struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// afterMicrosoftLogin — вхід у Microsoft = і вхід у Шаурму, як у випадку Google.
func (a *App) afterMicrosoftLogin(account model.Account, idToken string, sess *auth.Session) {
	if account.ID == "" || shaurmaHWID() == "" {
		sess.Finish(auth.Outcome{Phase: "done", Provider: "microsoft", Licensed: account.IsLicensed, Nickname: account.Username})
		return
	}
	pending := a.takeShaurmaPending()
	if cell, ok := a.shaurmaCell(account.ID); ok {
		sess.Finish(auth.Outcome{Phase: "done", Provider: "microsoft", Licensed: account.IsLicensed, Nickname: account.Username})
		if account.IsLicensed && !cell.Licensed() {
			a.emit("shaurma-account:upgrade-available", map[string]any{
				"message": "У цього акаунта з'явилася ліцензія. Переоформіть акаунт Шаурми як ліцензійний, щоб нік і скін бралися з Mojang.",
			})
		} else if cell.Licensed() {
			go func() {
				defer crashguard.Recover("afterMicrosoftLogin")
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if _, err := a.shaurmaManager().SyncNickname(ctx, account.ID); err == nil {
					a.emit("shaurma-account:changed", "")
				}
			}()
		}
		return
	}
	nick := strings.TrimSpace(account.Username)
	go func() {
		defer crashguard.Recover("afterMicrosoftLogin")
		a.emit("shaurma-account:autocreate", shaurmaAutoCreateEvent{Status: "start"})
		registered, pageSess, err := a.recoverOrRegisterMicrosoft(account, nick, pending, idToken, sess)
		if err != nil {
			pageSess.Finish(auth.Outcome{Phase: "done", Provider: "microsoft", Licensed: account.IsLicensed,
				Nickname: account.Username,
				Warning:  "Акаунт Шаурми створити не вдалося: " + err.Error() + " Спробуйте ще раз у розділі «Акаунт» лаунчера."})
			a.emit("shaurma-account:autocreate", shaurmaAutoCreateEvent{Status: "error", Message: err.Error()})
			return
		}
		pageSess.Finish(auth.Outcome{Phase: "done", Provider: "microsoft", Registered: registered,
			Licensed: account.IsLicensed, Nickname: account.Username})
		a.emit("shaurma-account:autocreate", shaurmaAutoCreateEvent{Status: "ok"})
	}()
}

func (a *App) recoverOrRegisterMicrosoft(account model.Account, nick string, pending *shaurmaid.Pending, idToken string, sess *auth.Session) (registered bool, pageSess *auth.Session, err error) {
	pageSess = sess
	if pending == nil || idToken == "" {
		sess.Finish(auth.Outcome{Phase: "done", Provider: "microsoft", Licensed: account.IsLicensed, Nickname: account.Username})
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		oidcMu.Lock()
		if oidcCancel != nil {
			oidcCancel()
		}
		oidcCancel = cancel
		oidcMu.Unlock()
		defer cancel()
		p, perr := a.shaurmaManager().Prepare()
		if perr != nil {
			return false, pageSess, a.shaurmaUserError(perr)
		}
		tok, s2, terr := a.oidcIDTokenSession(ctx, "microsoft", p.Nonce())
		pageSess = s2
		if terr != nil {
			return false, pageSess, a.shaurmaUserError(terr)
		}
		pending, idToken = p, tok
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	rec, rerr := a.shaurmaManager().Recover(ctx, pending, "microsoft", idToken)
	switch {
	case rerr == nil:
		if err := a.finishRecoveredMicrosoft(account, rec); err != nil {
			return false, pageSess, err
		}
		return false, pageSess, nil
	case isDeviceLimit(rerr):
		_, derr := a.deferForDeviceLimit(rerr, pending, "microsoft", idToken, func(r *shaurmaid.Recovered) (SignInResult, error) {
			if err := a.finishRecoveredMicrosoft(account, r); err != nil {
				return SignInResult{}, err
			}
			return SignInResult{Status: "signed_in", Provider: "microsoft", Nickname: account.Username, Existing: true}, nil
		})
		if derr != nil {
			return false, pageSess, derr
		}
		return false, pageSess, errors.New("в акаунті вже максимум пристроїв — оберіть у лаунчері, який вилучити")
	case errors.Is(rerr, shaurmaid.ErrNoAccount):
		if err := a.registerShaurmaWithToken(account, nick, "microsoft", pending, idToken); err != nil {
			return false, pageSess, err
		}
		return true, pageSess, nil
	}
	return false, pageSess, a.shaurmaUserError(rerr)
}

// finishRecoveredMicrosoft — зберегти відновлений (пристрій додано до існуючого акаунта) локально й оновити UI.
func (a *App) finishRecoveredMicrosoft(account model.Account, rec *shaurmaid.Recovered) error {
	if err := a.shaurmaManager().Adopt(account.ID, rec); err != nil {
		return a.shaurmaUserError(err)
	}
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	if c := rec.Cell(); account.IsLicensed && !c.Licensed() {
		a.emit("shaurma-account:upgrade-available", map[string]any{
			"message": "У цього акаунта з'явилася ліцензія. Переоформіть акаунт Шаурми як ліцензійний, щоб нік і скін бралися з Mojang.",
		})
	} else if c.Licensed() {
		go func() {
			defer crashguard.Recover("finishRecoveredMicrosoft")
			sctx, scancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer scancel()
			if _, err := a.shaurmaManager().SyncNickname(sctx, account.ID); err == nil {
				a.emit("shaurma-account:changed", "")
			}
		}()
	}
	return nil
}

// SyncShaurmaNickname — ліцензійний акаунт: підтягнути актуальний нік з Mojang (через сервер).
func (a *App) SyncShaurmaNickname() (string, error) {
	acc := a.cfg.ActiveAccount()
	if acc.ID == "" {
		return "", errors.New("спершу додайте акаунт у лаунчері")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	nick, err := a.shaurmaManager().SyncNickname(ctx, acc.ID)
	if err != nil {
		return "", a.shaurmaUserError(err)
	}
	a.emit("shaurma-account:changed", "")
	a.socialOnAccountChanged()
	return nick, nil
}

// GetShaurmaProfile — повний профіль акаунта Шаурми активного акаунта лаунчера для сторінки «Акаунт».
func (a *App) GetShaurmaProfile() ShaurmaProfile {
	acc := a.cfg.ActiveAccount()
	p := ShaurmaProfile{LauncherAccountID: acc.ID, LauncherNick: acc.Username}
	if acc.ID == "" {
		p.Reason = "no_launcher_account"
		return p
	}
	if shaurmaHWID() == "" {
		p.Reason = "no_hwid"
		return p
	}
	cell, ok := a.shaurmaCell(acc.ID)
	if !ok {
		p.Reason = "no_shaurma_account"
		if _, err := a.shaurmaManager().CellState(acc.ID); errors.Is(err, shaurmaid.ErrStorageUnavailable) {
			p.Reason = "storage_unavailable"
		}
		return p
	}
	p.HasAccount = true
	p.AccountID, p.Nickname, p.Type, p.UUID, p.CreatedAt = cell.AccountID, cell.Nickname, cell.Type, cell.UUID, cell.CreatedAt
	p.Licensed, p.NickLocked = cell.Licensed(), cell.Licensed()
	p.CanUpgrade = acc.IsLicensed && !cell.Licensed()

	playtime := a.cfg.GetPlaytime()
	for _, secs := range playtime {
		p.GameSeconds += secs
	}
	p.BuildsCount = len(playtime)
	if svc := a.socialService(); svc != nil && svc.Running() {
		p.Friends = len(svc.Snapshot().Friends)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if prof, err := a.shaurmaManager().Profile(ctx, acc.ID); err == nil && prof != nil {
		if prof.Nickname != "" {
			p.Nickname = prof.Nickname
		}
		if prof.Type != "" {
			p.Type = prof.Type
			p.Licensed = prof.Type == shaurmaid.TypeLicensed
			p.NickLocked = p.Licensed
		}
		if prof.UUID != "" {
			p.UUID = prof.UUID
		}
		if prof.CreatedAt != 0 {
			p.CreatedAt = prof.CreatedAt
		}
		p.NickChangesLeft, p.NickResetAt = prof.NickChangesLeft, prof.NickResetAt
		p.Handle, p.HandleNextChangeAt = prof.Handle, prof.HandleNextChangeAt
		p.Bio, p.Color = social.SanitizeBio(prof.Bio), social.SanitizeColor(prof.Color)
	}
	return p
}

var legacyPurgeOnce sync.Once

// purgeLegacyAccountData прибирає файли акаунтів, які лаунчер не використовує.
func (a *App) purgeLegacyAccountData() {
	legacyPurgeOnce.Do(func() {
		base := filepath.Join(a.cfg.Dir(), ".shaurma")
		_ = os.Remove(filepath.Join(a.cfg.Dir(), "skin-auth.json"))
		_ = safedel.RemoveAll(filepath.Join(base, "social-auth"))
		_ = safedel.RemoveAll(filepath.Join(base, "keys"))
		if ents, err := os.ReadDir(filepath.Join(base, "social")); err == nil {
			for _, e := range ents {
				n := e.Name()
				if strings.HasPrefix(n, "google-") || strings.HasPrefix(n, "ms-") {
					_ = safedel.RemoveAll(filepath.Join(base, "social", n))
				}
			}
		}
	})
}

var (
	ticketMu    sync.Mutex
	ticketCache = map[string]struct {
		tok string
		exp time.Time
	}{}
)

// shaurmaACLTicket — підписаний VPS-тікет (10 хв) для ACL збірок.
func (a *App) shaurmaACLTicket(launcherID string) string {
	ticketMu.Lock()
	if c, ok := ticketCache[launcherID]; ok && time.Until(c.exp) > time.Minute {
		ticketMu.Unlock()
		return c.tok
	}
	ticketMu.Unlock()
	resp, err := a.shaurmaRequest(launcherID, http.MethodPost, "/api/account/ticket", []byte("{}"))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var out struct {
		Ticket     string `json:"ticket"`
		ExpiresInS int    `json:"expiresInS"`
	}
	if err := decodeJSONLimited(resp.Body, &out); err != nil || out.Ticket == "" {
		return ""
	}
	ticketMu.Lock()
	ticketCache[launcherID] = struct {
		tok string
		exp time.Time
	}{out.Ticket, time.Now().Add(time.Duration(out.ExpiresInS) * time.Second)}
	ticketMu.Unlock()
	return out.Ticket
}
