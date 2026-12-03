package main

import (
	"errors"
	"fmt"
	"shaurma-launcher-backend/internal/auth"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/xbox"
	"strings"
)

func (a *App) GetAccounts() []model.Account {
	src := a.cfg.GetUserAccounts()
	accounts := make([]model.Account, len(src))
	for i := range src {
		accounts[i] = src[i].Public()
	}
	a.markShaurmaSkinAccounts(accounts)
	return accounts
}

// GetAccountHead повертає data URL 2D-голови акаунта (64x64 PNG).
func (a *App) GetAccountHead(uuid, username string, licensed bool) string {
	if a.avatars == nil {
		return ""
	}
	return a.avatars.Head(uuid, username, licensed)
}

// StartMSLogin запускає спільний локальний callback-сервер.
func (a *App) StartMSLogin() (string, error) {
	return a.msAuth.StartLoginWithNonce(a.shaurmaLoginPrepare())
}

// AwaitMSLogin блокується.
func (a *App) AwaitMSLogin() (SignInResult, error) {
	sess := a.msAuth.Session()
	account, err := a.msAuth.AwaitLogin()
	if err != nil {
		var nl *auth.NoLicenseError
		if errors.As(err, &nl) {
			r, nlErr := a.signInMicrosoftWithoutLicense(nl, sess)
			finishSignInPage(sess, r, nlErr)
			return r, nlErr
		}
		return SignInResult{}, err
	}
	idToken := account.MsIDToken
	account.MsIDToken = ""
	var saveErr error
	if _, exists := a.cfg.GetAccountByID(account.ID); exists {
		saveErr = a.cfg.UpdateAccount(*account)
	} else {
		saveErr = a.cfg.AddAccount(*account)
	}
	if saveErr == nil {
		a.invalidatePackCache()
		a.afterMicrosoftLogin(*account, idToken, sess)
	} else {
		finishSignInPage(sess, SignInResult{}, saveErr)
	}
	return SignInResult{Status: "signed_in", Provider: "microsoft", Nickname: account.Username, Licensed: true}, saveErr
}

// CancelMSLogin перериває очікування AwaitMSLogin (кнопка «Скасувати»).
func (a *App) CancelMSLogin() {
	a.msAuth.CancelLogin()
}

func (a *App) LoginPirate(username string) error {
	account, err := a.pirate.Login(username)
	if err != nil {
		return err
	}
	if err := a.cfg.AddAccount(*account); err != nil {
		return err
	}
	a.invalidatePackCache()
	return nil
}

// RemoveAccount видаляє акаунт.
func (a *App) RemoveAccount(accountID string) error {
	acc, _ := a.cfg.GetAccountByID(accountID)
	if err := a.cfg.RemoveAccount(accountID); err != nil {
		return err
	}
	_ = acc
	a.invalidatePackCache()
	a.socialForgetMS(acc)
	a.socialOnAccountChanged()
	return nil
}

type RenameOfflineAccountResult struct {
	Account     model.Account `json:"account"`
	SkinWarning string        `json:"skinWarning,omitempty"`
}

// RenameOfflineAccount перейменовує існуючий офлайн (Шаурма) акаунт.
func (a *App) RenameOfflineAccount(oldAccountID, newUsername string) (RenameOfflineAccountResult, error) {
	old, ok := a.cfg.GetAccountByID(oldAccountID)
	if !ok {
		return RenameOfflineAccountResult{}, fmt.Errorf("акаунт не знайдено")
	}
	if old.IsLicensed {
		return RenameOfflineAccountResult{}, fmt.Errorf("перейменування доступне лише для Шаурма-акаунтів")
	}
	newAccount, err := a.pirate.Login(newUsername)
	if err != nil {
		return RenameOfflineAccountResult{}, err
	}
	if newAccount.Username == old.Username {
		return RenameOfflineAccountResult{Account: old}, nil
	}
	for _, other := range a.cfg.GetAccounts() {
		if other.ID != old.ID && strings.EqualFold(other.Username, newAccount.Username) {
			return RenameOfflineAccountResult{}, fmt.Errorf("акаунт з ніком «%s» вже є в лаунчері", newAccount.Username)
		}
	}

	skinErr := a.renameSkinNicknameIfMatches(old.Username, newAccount.Username)

	if err := a.cfg.ReplaceAccountID(old.ID, *newAccount); err != nil {
		return RenameOfflineAccountResult{}, err
	}
	if a.customPacks != nil {
		_ = a.customPacks.RenameAccountRefs(old.ID, newAccount.ID)
	}
	if a.wardrobe != nil {
		_ = a.wardrobe.RenameAccountPresets(old.Username, newAccount.Username)
	}
	a.invalidatePackCache()

	result := RenameOfflineAccountResult{Account: newAccount.Public()}
	if skinErr != nil {
		result.SkinWarning = fmt.Sprintf("нік акаунта змінено, але нік скін-акаунта — ні: %s (скін і надалі роздається за старим ніком; поправте вручну в «Скін-акаунт»)", skinErr.Error())
	}
	return result, nil
}

// ReorderAccounts змінює порядок акаунтів у списку (наприклад, у налаштуваннях — кнопки вгору/вниз).
func (a *App) ReorderAccounts(ids []string) error { return a.cfg.ReorderAccounts(ids) }

// SetActiveAccount перемикає акаунт.
func (a *App) SetActiveAccount(accountID string) error {
	if err := a.cfg.SetActiveAccountID(accountID); err != nil {
		return err
	}
	a.invalidatePackCache()
	a.applyP2PToggle()
	a.socialOnAccountChanged()
	return nil
}

// socialTokens повертає дійсну пару (token, uhs) соціального XSTS для активного ліцензійного акаунта.
func (a *App) socialTokens(force bool) (string, string, error) {
	acc := a.cfg.ActiveAccount()
	if !acc.IsLicensed {
		return "", "", fmt.Errorf("друзі доступні лише для ліцензійних акаунтів Microsoft")
	}
	if !force && acc.XblToken != "" && acc.XblUHS != "" {
		return acc.XblToken, acc.XblUHS, nil
	}
	if acc.RefreshToken == "" {
		return "", "", fmt.Errorf("немає Microsoft-токена — увійдіть в акаунт заново")
	}
	refreshed, err := a.msAuth.RefreshTokens(acc.RefreshToken)
	if err != nil {
		return "", "", fmt.Errorf("Xbox соціальні токени недоступні: %w", err)
	}
	acc = *refreshed
	if acc.ID != "" {
		_ = a.cfg.UpdateAccount(acc)
	}
	if acc.XblToken != "" && acc.XblUHS != "" {
		return acc.XblToken, acc.XblUHS, nil
	}
	if acc.MsAccessToken == "" {
		return "", "", fmt.Errorf("немає Microsoft-токена — увійдіть в акаунт заново")
	}
	token, uhs, xuid, gt, err := a.msAuth.RefreshSocial(acc.MsAccessToken)
	if err != nil {
		return "", "", fmt.Errorf("Xbox соціальні токени недоступні: %w", err)
	}
	acc.XblToken, acc.XblUHS, acc.XboxUserID, acc.Gamertag = token, uhs, xuid, gt
	if acc.ID != "" {
		_ = a.cfg.UpdateAccount(acc)
	}
	return token, uhs, nil
}

// xboxAcceptLanguage перетворює мову UI.
func xboxAcceptLanguage(lang string) string {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return "en-US"
	}
	return strings.ReplaceAll(lang, "_", "-")
}

// getXboxFriends повертає список друзів активного акаунта (People Hub) з присутністю.
func (a *App) getXboxFriends() ([]model.XboxFriend, error) {
	a.xbox.SetLang(xboxAcceptLanguage(a.cfg.GetSettings().Language))
	type peopleWithPresence struct {
		people []xbox.Friend
		pres   []xbox.PresenceInfo
	}
	data, err := withXboxTokens(a, func(token, uhs string) (peopleWithPresence, error) {
		people, err := a.xbox.People(token, uhs)
		if err != nil {
			return peopleWithPresence{}, err
		}
		xuids := make([]string, 0, len(people))
		for _, p := range people {
			if p.XUID != "" {
				xuids = append(xuids, p.XUID)
			}
		}
		pres, err := a.xbox.Presence(token, uhs, xuids)
		if err != nil {
			pres = nil
		}
		return peopleWithPresence{people, pres}, nil
	})
	if err != nil {
		return nil, err
	}
	people, pres := data.people, data.pres
	presByXUID := map[string]xbox.PresenceInfo{}
	for _, p := range pres {
		presByXUID[p.XUID] = p
	}

	out := make([]model.XboxFriend, 0, len(people))
	for _, p := range people {
		f := model.XboxFriend{
			XUID:     p.XUID,
			Gamertag: p.Gamertag,
			Avatar:   p.DisplayPicRaw,
			State:    "offline",
		}
		if pr, ok := presByXUID[p.XUID]; ok {
			switch pr.State {
			case "Online", "Away":
				f.State = "online"
			}
			if pr.TitleID != 0 {
				f.State = "in-game"
				f.Title = pr.Title
				f.TitleID = pr.TitleID
				f.RichPresence = pr.RichPresence
				if xbox.IsMinecraft(pr.TitleID) {
					if addr := xbox.JoinAddress(pr.RichPresence); addr != "" {
						f.Joinable = true
						f.JoinAddress = addr
					}
				}
			}
		} else if p.PresenceState == "Online" || p.PresenceState == "Away" {
			f.State = "online"
			f.RichPresence = p.PresenceText
		}
		out = append(out, f)
	}
	return out, nil
}

// addXboxFriend додає друга активного акаунта за gamertag.
func (a *App) addXboxFriend(gamertag string) (model.XboxFriend, error) {
	a.xbox.SetLang(xboxAcceptLanguage(a.cfg.GetSettings().Language))
	f, err := withXboxTokens(a, func(token, uhs string) (xbox.Friend, error) {
		return a.xbox.AddFriend(token, uhs, gamertag)
	})
	if err != nil {
		return model.XboxFriend{}, err
	}
	return model.XboxFriend{
		XUID:     f.XUID,
		Gamertag: f.Gamertag,
		Avatar:   f.DisplayPicRaw,
		State:    "offline",
	}, nil
}

// getXboxPrivacy повертає налаштування приватності Xbox + локальний перемикач сповіщень про онлайн.
func (a *App) getXboxPrivacy() (*model.XboxPrivacy, error) {
	a.xbox.SetLang(xboxAcceptLanguage(a.cfg.GetSettings().Language))
	p, err := withXboxTokens(a, a.xbox.Privacy)
	if err != nil {
		return nil, err
	}
	return &model.XboxPrivacy{
		ShareFriendsList:    p.ShareFriendsList,
		AllowFriendRequests: p.AllowFriendRequests,
		OnlineNotify:        a.cfg.GetSettings().XboxOnlineNotify,
	}, nil
}

// setXboxOnlineNotify зберігає локальний перемикач сповіщень про онлайн друзів (settings.json).
func (a *App) setXboxOnlineNotify(enabled bool) error {
	s := a.cfg.GetSettings()
	s.XboxOnlineNotify = enabled
	return a.cfg.UpdateSettings(s)
}

// setXboxPrivacy змінює налаштування приватності Xbox Live акаунта.
func (a *App) setXboxPrivacy(shareFriendsList, allowFriendRequests string) error {
	a.xbox.SetLang(xboxAcceptLanguage(a.cfg.GetSettings().Language))
	settings := map[string]string{}
	if shareFriendsList != "" {
		settings["ShareFriendsList"] = shareFriendsList
	}
	if allowFriendRequests != "" {
		settings["AllowFriendRequests"] = allowFriendRequests
	}
	if len(settings) == 0 {
		return nil
	}
	_, err := withXboxTokens(a, func(token, uhs string) (struct{}, error) {
		return struct{}{}, a.xbox.SetPrivacy(token, uhs, settings)
	})
	return err
}

// withXboxTokens викликає fn із соціальними токенами Xbox і один раз повторює з оновленими, якщо токен прострочений.
func withXboxTokens[T any](a *App, fn func(token, uhs string) (T, error)) (T, error) {
	token, uhs, err := a.socialTokens(false)
	if err != nil {
		var zero T
		return zero, err
	}
	v, err := fn(token, uhs)
	if errors.Is(err, xbox.ErrUnauthorized) {
		if token, uhs, err = a.socialTokens(true); err == nil {
			v, err = fn(token, uhs)
		}
	}
	return v, err
}
