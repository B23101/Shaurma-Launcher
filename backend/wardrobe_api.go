package main

import (
	"encoding/base64"
	"fmt"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/skinproxy"
	"time"
)

// refreshAccountForWardrobe — TokenRefresher для internal/wardrobe.
func (a *App) refreshAccountForWardrobe(accountID string) (model.Account, error) {
	accounts := a.cfg.GetAccounts()
	var account model.Account
	found := false
	for _, acc := range accounts {
		if acc.ID == accountID {
			account = acc
			found = true
			break
		}
	}
	if !found {
		return model.Account{}, fmt.Errorf("wardrobe: account not found")
	}

	if account.Type == "microsoft" {
		needRefresh := account.AccessToken == "" ||
			(account.ExpiresAt > 0 && time.Now().UnixMilli() > account.ExpiresAt-5*60*1000)
		if needRefresh && account.RefreshToken != "" {
			refreshed, err := a.msAuth.RefreshTokens(account.RefreshToken)
			if err != nil {
				return model.Account{}, wrapRefreshErrFor("wardrobe: token refresh", account, err)
			}
			account = *refreshed
			_ = a.cfg.UpdateAccount(account)
		}
	}
	return account, nil
}

// GetWardrobePresets повертає пресети гардеробу конкретного акаунта.
func (a *App) GetWardrobePresets(accountID string) []model.SkinPreset {
	acc := a.accountByID(accountID)
	return a.wardrobe.ListPresets(acc.Username)
}

// DeleteWardrobePreset видаляє пресет за ID в межах акаунта.
func (a *App) DeleteWardrobePreset(accountID, presetID string) error {
	acc := a.accountByID(accountID)
	return a.wardrobe.DeletePreset(acc.Username, presetID)
}

// ReorderWardrobePresets переставляє пресети акаунта у порядок.
func (a *App) ReorderWardrobePresets(accountID string, presetIDs []string) []model.SkinPreset {
	acc := a.accountByID(accountID)
	return a.wardrobe.ReorderPresets(acc.Username, presetIDs)
}

// UpdateWardrobePreset оновлює існуючий пресет: назва, тип рук і плащ (кнопка «Зберегти» у редакторі пресету).
func (a *App) UpdateWardrobePreset(accountID, presetID, name string, slim bool, capeURL string) (model.SkinPreset, error) {
	acc := a.accountByID(accountID)
	return a.wardrobe.UpdatePreset(acc.Username, presetID, name, slim, capeURL)
}

// SaveWardrobeLocalSkin створює пресет із власноруч завантаженого PNG.
func (a *App) SaveWardrobeLocalSkin(accountID, name, skinPNGBase64 string, slim bool) (model.SkinPreset, error) {
	data, err := base64.StdEncoding.DecodeString(skinPNGBase64)
	if err != nil {
		return model.SkinPreset{}, fmt.Errorf("wardrobe: invalid skin data: %w", err)
	}
	acc := a.accountByID(accountID)
	return a.wardrobe.SaveLocalSkin(acc.Username, name, data, slim)
}

// UpdateWardrobePresetSkin оновлює скін існуючого пресету.
func (a *App) UpdateWardrobePresetSkin(accountID, presetID, skinPNGBase64 string, slim bool) (model.SkinPreset, error) {
	data, err := base64.StdEncoding.DecodeString(skinPNGBase64)
	if err != nil {
		return model.SkinPreset{}, fmt.Errorf("wardrobe: invalid skin data: %w", err)
	}
	acc := a.accountByID(accountID)
	return a.wardrobe.UpdatePresetSkin(acc.Username, presetID, data, slim)
}

// LookupWardrobePlayer шукає гравця за ніком на Mojang для превʼю в модалці "Скопіювати скін гравця".
func (a *App) LookupWardrobePlayer(nickname string) (*model.PlayerProfile, error) {
	return a.wardrobe.LookupPlayer(nickname)
}

// CopyWardrobePlayerSkin завершує фічу "Скопіювати скін гравця".
func (a *App) CopyWardrobePlayerSkin(accountID string, profile model.PlayerProfile, includeCape bool) (model.SkinPreset, error) {
	acc := a.accountByID(accountID)
	return a.wardrobe.CopyPlayerSkin(acc.Username, profile, includeCape)
}

// ApplyWardrobePreset вивантажує скін пресету на вказаний ліцензійний акаунт (Mojang API).
func (a *App) ApplyWardrobePreset(accountID, presetID string) error {
	handled, err := a.applyPresetToSkinServer(accountID, presetID)
	if err != nil {
		return err
	}
	if !handled {
		if err := a.wardrobe.ApplyPreset(accountID, presetID); err != nil {
			return err
		}
	}
	if acc := a.accountByID(accountID); acc.ID != "" {
		if p, ok := a.presetByID(acc.Username, presetID); ok {
			if err := a.applyPresetCape(accountID, p); err != nil {
				return fmt.Errorf("скін застосовано, але плащ не збережено: %w", err)
			}
		}
	}
	a.forgetMojangLook(accountID)
	uuid, username := "", ""
	for _, acc := range a.cfg.GetAccounts() {
		if acc.ID == accountID {
			uuid = acc.UUID
			username = acc.Username
			break
		}
	}
	if a.avatars != nil && (uuid != "" || username != "") {
		a.avatars.Invalidate(uuid, username)
	}
	a.emit("avatar:changed", accountID)
	return nil
}

// GetWardrobeOwnedCapes повертає плащі, доступні вказаному акаунту.
func (a *App) GetWardrobeOwnedCapes(accountID string) ([]model.CapeInfo, error) {
	return a.wardrobe.FetchOwnedCapes(accountID)
}

// SetWardrobeActiveCape вмикає плащ за ID на вказаному акаунті (порожній ID знімає плащ).
func (a *App) SetWardrobeActiveCape(accountID, capeID string) error {
	defer a.forgetMojangLook(accountID)
	return a.wardrobe.SetActiveCape(accountID, capeID)
}

// forgetMojangLook — після зміни скіна чи плаща гра має отримати новий вигляд, а не збережений у проксі.
func (a *App) forgetMojangLook(accountID string) {
	if acc := a.accountByID(accountID); acc.ID != "" {
		skinproxy.Current().ForgetMojang(acc.Username, acc.UUID)
	}
}

// GetWardrobeActivePresetID шукає серед збережених пресетів акаунта той.
func (a *App) GetWardrobeActivePresetID(accountID string) (string, error) {
	if id, handled, err := a.activeMatchingPresetFromSkinServer(accountID); handled {
		return id, err
	}
	return a.wardrobe.ActiveMatchingPresetIDWith(accountID, a.presetCapeMatcher(accountID))
}

// GetWardrobeActiveLook повертає поточний вигляд акаунта (активний скін + плащ) як data URL.
func (a *App) GetWardrobeActiveLook(accountID string) (*model.ActiveLook, error) {
	look, handled, err := a.activeLookFromSkinServer(accountID)
	if !handled {
		look, err = a.wardrobe.ActiveLook(accountID)
	}
	if err == nil && look != nil {
		a.applyGameCape(look, accountGameUUID(a.accountByID(accountID)), nil)
	}
	return look, err
}

// SaveWardrobeActiveLookPreset створює пресет з поточного вигляду акаунта.
func (a *App) SaveWardrobeActiveLookPreset(accountID, name string) (model.SkinPreset, error) {
	p, err := a.wardrobe.SaveActiveLookPreset(accountID, name)
	if err != nil {
		return p, err
	}
	// Пресет запам'ятовує і тип плаща, інакше його не відрізнити від такого самого скіна з плащем іншого типу.
	st, cerr := a.GetShaurmaCapesFor(accountID)
	if cerr != nil || (st.Source != "mojang" && st.Source != "shaurma") {
		return p, nil
	}
	capeID := ""
	if st.Source == "shaurma" {
		capeID = st.Active
	}
	if saved, serr := a.wardrobe.SetPresetCapeSystem(a.accountByID(accountID).Username, p.ID, st.Source, capeID); serr == nil {
		p = saved
	}
	return p, nil
}

// GetWardrobeTextureDataURL читає локально збережену текстуру пресету.
func (a *App) GetWardrobeTextureDataURL(path string) (string, error) {
	return a.wardrobe.TextureDataURL(path)
}

// GetWardrobeCapeDataURL завантажує плащ за Mojang-CDN URL і повертає data URL для превʼю плаща на 3D-моделі в редакторі пресету.
func (a *App) GetWardrobeCapeDataURL(capeURL string) (string, error) {
	return a.wardrobe.CapeDataURL(capeURL)
}

// GetWardrobeRemoteSkinDataURL завантажує довільну текстуру скіна за Mojang-CDN URL.
func (a *App) GetWardrobeRemoteSkinDataURL(skinURL string) (string, error) {
	return a.wardrobe.RemoteSkinDataURL(skinURL)
}
