package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"shaurma-launcher-backend/internal/creds"
	"shaurma-launcher-backend/internal/skinproxy"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/social"
	"shaurma-launcher-backend/internal/update"
)

func (a *App) skinRequest(method, path string, body []byte) (*http.Response, error) {
	return vpsPool().Do(nodeKeyFor(path, ""), func(base string) (*http.Request, error) {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequest(method, base+path, reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
		creds.Apply(req.Header, update.Token())
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	})
}

// Launch hook — викликається з LaunchInstance перед стартом JVM Спільний hook скінів для обох редакцій.
func (a *App) skinsDisabledFor(buildID string) bool {
	switch a.cfg.GetInstanceConfig(buildID).SkinSystemOverride {
	case "shaurma":
		return false
	case "mojang":
		return true
	}
	return a.cfg.GetSettings().DisableSkins
}

// msgSkinsDisabled — рядок консолі, коли збірка запускається без скінів Shaurma.
const msgSkinsDisabled = "Скін-систему Shaurma вимкнено для цієї збірки — запуск зі стандартними скінами Mojang"

func (a *App) prepareOfflineAccount(account model.Account, buildID, gameDir string) []string {
	_ = gameDir

	licensed := account.IsLicensed || account.Type == "microsoft"
	if a.skinsDisabledFor(buildID) {
		if buf := a.consoleBufFor(account.ID, buildID); buf != nil {
			buf.AppendLevel(console.LevelSystem, msgSkinsDisabled)
		}
		return nil
	}

	args, err := a.authlibJVMArgsOpt(account, licensed)
	if err != nil {
		if buf := a.consoleBufFor(account.ID, buildID); buf != nil {
			buf.AppendLevel(console.LevelWarn, "Скіни: інжектор не підготовлено — "+err.Error())
		}
		return nil
	}
	if buf := a.consoleBufFor(account.ID, buildID); buf != nil {
		buf.AppendLevel(console.LevelSystem, skinSourcesNote(args))
	}
	return args
}

// licensedAccountWithNick — чи є в лаунчері ліцензійний (Microsoft) акаунт із таким самим ніком.
func (a *App) licensedAccountWithNick(nick string) (model.Account, bool) {
	nick = strings.TrimSpace(nick)
	if nick == "" {
		return model.Account{}, false
	}
	for _, acc := range a.cfg.GetAccounts() {
		if acc.IsLicensed && strings.EqualFold(acc.Username, nick) {
			return acc, true
		}
	}
	return model.Account{}, false
}

// fetchSkinServerLook забирає поточний PNG скіна гравця з сервера скінів Shaurma.
func (a *App) fetchSkinServerLook(nickname string) (png []byte, slim bool, found bool, err error) {
	if a.cfg.GetSettings().DisableSkins {
		return nil, false, false, nil
	}
	resp, err := a.skinRequest(http.MethodGet, "/api/skin/by-nick/"+url.PathEscape(nickname), nil)
	if err != nil {
		return nil, false, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, false, skinAPIErr(resp)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, false, false, err
	}
	slim = resp.Header.Get("X-Skin-Model") == "slim"
	return data, slim, true, nil
}

// activeLookFromSkinServer — хук для App.GetWardrobeActiveLook.
func (a *App) activeLookFromSkinServer(accountID string) (look *model.ActiveLook, handled bool, err error) {
	acc := a.accountByID(accountID)
	if acc.ID == "" || acc.IsLicensed {
		return nil, false, nil
	}
	png, slim, found, ferr := a.fetchSkinServerLook(acc.Username)
	if ferr != nil {
		return nil, true, ferr
	}
	if !found {
		return nil, true, nil
	}
	return &model.ActiveLook{
		SkinDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
		SlimArms:    slim,
	}, true, nil
}

// GetFriendLook повертає вигляд (скін) довільного гравця Шаурми за ніком — для 3D-моделі у вікні профілю друга.
func (a *App) GetFriendLook(nickname string) (*model.ActiveLook, error) {
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		return nil, nil
	}
	png, slim, found, err := a.fetchSkinServerLook(nickname)
	if err != nil || !found {
		return nil, err
	}
	look := &model.ActiveLook{
		SkinDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
		SlimArms:    slim,
	}
	a.applyGameCape(look, skinproxy.OfflineUUID(nickname), func() string {
		if p, err := a.wardrobe.LookupPlayer(nickname); err == nil && p != nil && p.CapeURL != "" {
			if d, err := a.wardrobe.CapeDataURL(p.CapeURL); err == nil {
				return d
			}
		}
		return ""
	})
	return look, nil
}

// activeMatchingPresetFromSkinServer — хук для App.GetWardrobeActivePresetID.
func (a *App) activeMatchingPresetFromSkinServer(accountID string) (id string, handled bool, err error) {
	acc := a.accountByID(accountID)
	if acc.ID == "" || acc.IsLicensed {
		return "", false, nil
	}
	png, _, found, ferr := a.fetchSkinServerLook(acc.Username)
	if ferr != nil {
		return "", true, ferr
	}
	if !found {
		return "", true, nil
	}
	remoteHash := sha256.Sum256(png)
	capeMatch := a.presetCapeMatcher(accountID)
	for _, p := range a.wardrobe.ListPresets(acc.Username) {
		decided, ok := false, false
		if capeMatch != nil {
			decided, ok = capeMatch(p)
		}
		if decided && !ok {
			continue
		}
		if !decided && p.CapePath != "" {
			continue
		}
		localSkin, rerr := os.ReadFile(p.SkinPath)
		if rerr != nil {
			continue
		}
		if sha256.Sum256(localSkin) == remoteHash {
			return p.ID, true, nil
		}
	}
	return "", true, nil
}

// wireShaurmaAvatarResolver підключає avatar.Service.Head() до сервера скінів Shaurma для НЕліцензійних акаунтів.
func (a *App) wireShaurmaAvatarResolver() {
	if a.avatars == nil {
		return
	}
	a.avatars.SetShaurmaSkinResolver(func(username string) ([]byte, bool, error) {
		if a.cfg.GetSettings().DisableSkins {
			return nil, false, nil
		}
		resp, err := a.skinRequest(http.MethodGet, "/api/skin/by-nick/"+url.PathEscape(username), nil)
		if err != nil {
			return nil, false, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, false, nil
		}
		if resp.StatusCode != http.StatusOK {
			return nil, false, fmt.Errorf("skin by-nick: %s", resp.Status)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return nil, false, err
		}
		return data, true, nil
	})
}

func skinAPIErr(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return fmt.Errorf("сервер скінів (%d): %s", resp.StatusCode, e.Error)
	}
	return fmt.Errorf("сервер скінів: status %d", resp.StatusCode)
}

// applyPresetToSkinServer — хук для ApplyWardrobePreset (спільний app.go).
func (a *App) applyPresetToSkinServer(accountID, presetID string) (bool, error) {
	acc := a.accountByID(accountID)
	if acc.ID == "" || acc.IsLicensed {
		return false, nil
	}
	cell, ok := a.shaurmaCell(acc.ID)
	if !ok {
		return true, fmt.Errorf("цей акаунт без акаунта Шаурми: створіть його (Друзі → Акаунт Шаурми), щоб застосовувати скіни")
	}
	if !strings.EqualFold(cell.Nickname, acc.Username) {
		return true, fmt.Errorf("нік акаунта Шаурми «%s» відрізняється від ніка акаунта «%s»: скін у грі не з'явиться. Змініть нік у акаунті Шаурми", cell.Nickname, acc.Username)
	}
	if cell.Licensed() {
		return true, fmt.Errorf("акаунт Шаурми ліцензійного типу — нік і скін беруться з Mojang. Застосуйте пресет на ліцензійному акаунті (Minecraft → Скіни)")
	}

	var preset *model.SkinPreset
	for _, p := range a.wardrobe.ListPresets(acc.Username) {
		if p.ID == presetID {
			pp := p
			preset = &pp
			break
		}
	}
	if preset == nil {
		return true, fmt.Errorf("пресет не знайдено")
	}
	data, err := os.ReadFile(preset.SkinPath)
	if err != nil {
		return true, err
	}
	skinModel := "classic"
	if preset.SlimArms {
		skinModel = "slim"
	}
	return true, a.uploadSkinFor(acc.ID, base64.StdEncoding.EncodeToString(data), skinModel)
}

// markShaurmaSkinAccounts — хук для App.GetAccounts.
func (a *App) markShaurmaSkinAccounts(accounts []model.Account) {
	for i := range accounts {
		if accounts[i].IsLicensed {
			continue
		}
		if _, ok := a.licensedAccountWithNick(accounts[i].Username); ok {
			accounts[i].LicensedNickMine = true
		}
		if _, ok := a.shaurmaCell(accounts[i].ID); ok {
			accounts[i].IsShaurmaSkinAccount = true
		}
	}
}

// renameSkinNicknameIfMatches переносить скін на новий нік офлайн-акаунта.
func (a *App) renameSkinNicknameIfMatches(oldUsername, newUsername string) error {
	for _, acc := range a.cfg.GetAccounts() {
		if acc.IsLicensed || !strings.EqualFold(acc.Username, oldUsername) && !strings.EqualFold(acc.Username, newUsername) {
			continue
		}
		cell, ok := a.shaurmaCell(acc.ID)
		if !ok || !strings.EqualFold(cell.Nickname, oldUsername) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return a.shaurmaManager().SetNickname(ctx, acc.ID, newUsername)
	}
	return nil
}

// UploadSkin завантажує PNG (base64) як скін активного акаунта лаунчера.
func (a *App) UploadSkin(pngBase64, model string) error {
	return a.uploadSkinFor(a.cfg.ActiveAccount().ID, pngBase64, model)
}

func (a *App) uploadSkinFor(launcherID, pngBase64, model string) error {
	cell, ok := a.shaurmaCell(launcherID)
	if !ok {
		return fmt.Errorf("створіть акаунт Шаурми для цього акаунта, щоб завантажувати скін")
	}
	if cell.Licensed() {
		return fmt.Errorf("акаунт Шаурми ліцензійного типу: нік і скін беруться з Mojang, тут скін не змінити. Змініть скін на ліцензійному акаунті (Minecraft → Скіни)")
	}
	body, _ := json.Marshal(map[string]string{"png": pngBase64, "model": model})
	resp, err := a.shaurmaRequest(launcherID, http.MethodPost, "/api/skin", body)
	if err != nil {
		if errors.Is(err, social.ErrServerRejected) {
			return fmt.Errorf("сервер Шаурми зараз не приймає вхід (помилка сервера)")
		}
		if errors.Is(err, social.ErrNotLoggedIn) {
			return fmt.Errorf("акаунт Шаурми недоступний на цьому комп'ютері")
		}
		return fmt.Errorf("немає зв'язку з сервером скінів")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("скіни можна міняти не частіше ніж раз на 10 секунд")
	}
	if resp.StatusCode != http.StatusOK {
		return skinAPIErr(resp)
	}
	if a.avatars != nil && cell.Nickname != "" {
		a.avatars.Invalidate("", cell.Nickname)
	}
	a.emit("avatar:changed", "")
	return nil
}

// skinSourcesNote — рядок для консолі збірки: які джерела скінів діють.
func skinSourcesNote(args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-javaagent:") && strings.Contains(arg, "=http://127.0.0.1:") {
			return "Скіни: локальний проксі Shaurma/Mojang; ігрова авторизація напряму до Mojang"
		}
	}
	return "Скіни: запасний шлях Shaurma для офлайн-акаунта без токенів"
}
