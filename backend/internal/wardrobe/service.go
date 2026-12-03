// Package wardrobe реалізує сторінку "Гардероб".
package wardrobe

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/imagemime"
	"strings"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/store"
)

// TokenRefresher — колбек у App.
type TokenRefresher func(accountID string) (model.Account, error)

type Service struct {
	store    *Store
	mojang   *mojangClient
	skinsDir string

	refresh TokenRefresher
}

func NewService(skinsDir string, refresh TokenRefresher) *Service {
	return &Service{
		store:    NewStore(skinsDir),
		mojang:   newMojangClient(),
		skinsDir: skinsDir,
		refresh:  refresh,
	}
}

// NewServiceDB створює сервіс гардеробу.
func NewServiceDB(st *store.Store, skinsDir string, refresh TokenRefresher) *Service {
	return &Service{
		store:    NewStoreDB(st, skinsDir),
		mojang:   newMojangClient(),
		skinsDir: skinsDir,
		refresh:  refresh,
	}
}

func (s *Service) ListPresets(username string) []model.SkinPreset { return s.store.List(username) }

func (s *Service) DeletePreset(username, id string) error { return s.store.Delete(username, id) }

// SkinsDir — каталог PNG-текстур пресетів (для maintenance-бота).
func (s *Service) SkinsDir() string { return s.store.SkinsDir() }

// AllReferencedTextures — усі PNG (skin/cape), на які посилаються пресети будь-якого акаунта.
func (s *Service) AllReferencedTextures() []string { return s.store.AllReferencedTextures() }

// ReorderPresets переставляє пресети акаунта у порядок.
func (s *Service) ReorderPresets(username string, presetIDs []string) []model.SkinPreset {
	return s.store.Reorder(username, presetIDs)
}

// RenameAccountPresets переносить пресети гардеробу зі старого ніка офлайн-акаунта на новий.
func (s *Service) RenameAccountPresets(oldUsername, newUsername string) error {
	return s.store.RenameAccount(oldUsername, newUsername)
}

// SaveLocalSkin створює/оновлює пресет із PNG-байтів скіна.
func (s *Service) SaveLocalSkin(username, name string, skinPNG []byte, slim bool) (model.SkinPreset, error) {
	skinPath, err := s.writeTexture("skin", skinPNG)
	if err != nil {
		return model.SkinPreset{}, err
	}
	return s.store.Save(username, model.SkinPreset{
		Name:     name,
		SkinPath: skinPath,
		SlimArms: slim,
		Source:   "local",
	})
}

// uniqueName повертає назву пресета, що НЕ збігається з жодним існуючим пресетом акаунта.
func (s *Service) uniqueName(username, base string) string {
	taken := map[string]bool{}
	for _, p := range s.store.List(username) {
		taken[p.Name] = true
	}
	if base == "" || !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s (%d)", base, i)
		if !taken[cand] {
			return cand
		}
	}
}

// UpdatePresetSkin оновлює скін існуючого пресету.
func (s *Service) UpdatePresetSkin(username, presetID string, skinPNG []byte, slim bool) (model.SkinPreset, error) {
	list := s.store.List(username)
	var preset *model.SkinPreset
	for i := range list {
		if list[i].ID == presetID {
			preset = &list[i]
			break
		}
	}
	if preset == nil {
		return model.SkinPreset{}, errors.New("wardrobe: preset not found")
	}
	skinPath, err := s.writeTexture("skin", skinPNG)
	if err != nil {
		return model.SkinPreset{}, err
	}
	preset.SkinPath = skinPath
	preset.SlimArms = slim
	return s.store.Save(username, *preset)
}

// UpdatePreset оновлює існуючий пресет: назва, тип рук і плащ (кнопка «Зберегти» у редакторі пресету).
func (s *Service) UpdatePreset(username, presetID, name string, slim bool, capeURL string) (model.SkinPreset, error) {
	list := s.store.List(username)
	var preset *model.SkinPreset
	for i := range list {
		if list[i].ID == presetID {
			preset = &list[i]
			break
		}
	}
	if preset == nil {
		return model.SkinPreset{}, errors.New("wardrobe: preset not found")
	}

	name = strings.TrimSpace(name)
	if name == "" {
		name = preset.Name
	}
	preset.Name = name
	preset.SlimArms = slim
	if capeURL == "" {
		preset.CapePath = ""
		preset.CapeURL = ""
	} else if capeURL != preset.CapeURL {
		capeBytes, err := s.mojang.DownloadTexture(capeURL)
		if err != nil {
			return model.SkinPreset{}, err
		}
		capePath, err := s.writeTexture("cape", capeBytes)
		if err != nil {
			return model.SkinPreset{}, err
		}
		preset.CapePath = capePath
		preset.CapeURL = capeURL
	}

	return s.store.Save(username, *preset)
}

// LookupPlayer шукає гравця за ніком на Mojang і повертає превʼю.
func (s *Service) LookupPlayer(nickname string) (*model.PlayerProfile, error) {
	if len(nickname) < 3 || len(nickname) > 16 {
		return nil, errors.New("wardrobe: invalid nickname length")
	}
	return s.mojang.LookupByNickname(nickname)
}

// CopyPlayerSkin завершує фічу "Скопіювати скін гравця".
func (s *Service) CopyPlayerSkin(username string, profile model.PlayerProfile, includeCape bool) (model.SkinPreset, error) {
	skinBytes, err := s.mojang.DownloadTexture(profile.SkinURL)
	if err != nil {
		return model.SkinPreset{}, err
	}
	skinPath, err := s.writeTexture("skin", skinBytes)
	if err != nil {
		return model.SkinPreset{}, err
	}

	preset := model.SkinPreset{
		Name:       s.uniqueName(username, profile.Nickname),
		SkinPath:   skinPath,
		SlimArms:   profile.SlimArms,
		Source:     "mojang-copy",
		SourceNick: profile.Nickname,
	}

	if includeCape && profile.CapeURL != "" {
		capeBytes, err := s.mojang.DownloadTexture(profile.CapeURL)
		if err == nil {
			capePath, err := s.writeTexture("cape", capeBytes)
			if err == nil {
				preset.CapePath = capePath
				preset.CapeURL = profile.CapeURL
			}
		}
	}

	return s.store.Save(username, preset)
}

// ApplyPreset вивантажує скін пресету на ліцензійний акаунт користувача.
func (s *Service) ApplyPreset(accountID string, presetID string) error {
	account, err := s.refresh(accountID)
	if err != nil {
		return err
	}
	var preset *model.SkinPreset
	for _, p := range s.store.List(account.Username) {
		if p.ID == presetID {
			pp := p
			preset = &pp
			break
		}
	}
	if preset == nil {
		return errors.New("wardrobe: preset not found")
	}

	skinBytes, err := os.ReadFile(preset.SkinPath)
	if err != nil {
		return err
	}
	if err != nil {
		return err
	}
	if !account.IsLicensed || account.AccessToken == "" {
		return errors.New("wardrobe: apply skin requires a licensed Microsoft account")
	}

	if err := s.mojang.UploadSkin(account.AccessToken, skinBytes, preset.SlimArms); err != nil {
		return err
	}

	if preset.CapePath != "" {
		capes, err := s.mojang.FetchOwnedCapes(account.AccessToken)
		if err == nil {
			for _, c := range capes {
				if c.URL == preset.CapeURL {
					_ = s.mojang.SetActiveCape(account.AccessToken, c.ID)
					break
				}
			}
		}
	}

	return nil
}

// ActiveMatchingPresetID шукає серед збережених пресетів той.
func (s *Service) ActiveMatchingPresetID(accountID string) (string, error) {
	return s.ActiveMatchingPresetIDWith(accountID, nil)
}

// CapeMatcher вирішує збіг плаща пресету зі станом на сервері Шаурми.
type CapeMatcher func(p model.SkinPreset) (decided, match bool)

func (s *Service) ActiveMatchingPresetIDWith(accountID string, capeMatch CapeMatcher) (string, error) {
	account, err := s.refresh(accountID)
	if err != nil {
		return "", err
	}
	if !account.IsLicensed || account.AccessToken == "" {
		return "", nil
	}

	skinURL, capeURL, _, err := s.mojang.FetchOwnActiveTextures(account.AccessToken)
	if err != nil {
		return "", err
	}
	if skinURL == "" {
		return "", nil
	}

	remoteSkin, err := s.mojang.DownloadTexture(skinURL)
	if err != nil {
		return "", err
	}
	remoteSkinHash := sha256.Sum256(remoteSkin)

	var remoteCapeHash [32]byte
	hasRemoteCape := false
	if capeURL != "" {
		remoteCape, err := s.mojang.DownloadTexture(capeURL)
		if err == nil {
			remoteCapeHash = sha256.Sum256(remoteCape)
			hasRemoteCape = true
		}
	}

	for _, p := range s.store.List(account.Username) {
		localSkin, err := os.ReadFile(p.SkinPath)
		if err != nil {
			continue
		}
		if sha256.Sum256(localSkin) != remoteSkinHash {
			continue
		}

		if capeMatch != nil {
			if decided, ok := capeMatch(p); decided {
				if ok {
					return p.ID, nil
				}
				continue
			}
		}

		presetHasCape := p.CapePath != ""
		if presetHasCape != hasRemoteCape {
			continue
		}
		if presetHasCape {
			localCape, err := os.ReadFile(p.CapePath)
			if err != nil || sha256.Sum256(localCape) != remoteCapeHash {
				continue
			}
		}

		return p.ID, nil
	}

	return "", nil
}

func (s *Service) FetchOwnedCapes(accountID string) ([]model.CapeInfo, error) {
	account, err := s.refresh(accountID)
	if err != nil {
		return nil, err
	}
	return s.mojang.FetchOwnedCapes(account.AccessToken)
}

func (s *Service) SetActiveCape(accountID, capeID string) error {
	account, err := s.refresh(accountID)
	if err != nil {
		return err
	}
	return s.mojang.SetActiveCape(account.AccessToken, capeID)
}

// SnapshotActiveLook знімає поточний вигляд ліцензійного акаунта до застосування пресета збірки.
func (s *Service) SnapshotActiveLook(accountID string) (skinPNG []byte, slim bool, capeID string, hasCape bool, err error) {
	account, err := s.refresh(accountID)
	if err != nil {
		return nil, false, "", false, err
	}
	if !account.IsLicensed || account.AccessToken == "" {
		return nil, false, "", false, errors.New("wardrobe: licensed account required")
	}

	skinURL, _, slim, err := s.mojang.FetchOwnActiveTextures(account.AccessToken)
	if err != nil {
		return nil, false, "", false, err
	}
	if skinURL != "" {
		if b, derr := s.mojang.DownloadTexture(skinURL); derr == nil {
			skinPNG = b
		}
	}

	if capes, cerr := s.mojang.FetchOwnedCapes(account.AccessToken); cerr == nil {
		for _, c := range capes {
			if c.Active {
				capeID = c.ID
				hasCape = true
				break
			}
		}
	}
	return skinPNG, slim, capeID, hasCape, nil
}

// RestoreLook повертає акаунту вигляд зі снапшота «Скіна збірки».
func (s *Service) RestoreLook(accountID string, skinPNG []byte, slim bool, capeID string, hasCape bool) error {
	account, err := s.refresh(accountID)
	if err != nil {
		return err
	}
	if !account.IsLicensed || account.AccessToken == "" {
		return errors.New("wardrobe: licensed account required")
	}

	if len(skinPNG) > 0 {
		if err := s.mojang.UploadSkin(account.AccessToken, skinPNG, slim); err != nil {
			return fmt.Errorf("restore skin: %w", err)
		}
	}

	if hasCape && capeID != "" {
		if err := s.mojang.SetActiveCape(account.AccessToken, capeID); err != nil {
			return fmt.Errorf("restore cape: %w", err)
		}
	} else if !hasCape {
		if err := s.mojang.SetActiveCape(account.AccessToken, ""); err != nil {
			return fmt.Errorf("clear cape: %w", err)
		}
	}
	return nil
}

// ActiveLook повертає те.
func (s *Service) ActiveLook(accountID string) (*model.ActiveLook, error) {
	account, err := s.refresh(accountID)
	if err != nil {
		return nil, err
	}
	if !account.IsLicensed || account.AccessToken == "" {
		return nil, nil
	}

	skinURL, capeURL, slim, err := s.mojang.FetchOwnActiveTextures(account.AccessToken)
	if err != nil {
		return nil, err
	}
	if skinURL == "" {
		return nil, nil
	}

	skinBytes, err := s.mojang.DownloadTexture(skinURL)
	if err != nil {
		return nil, err
	}
	look := &model.ActiveLook{
		SkinDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(skinBytes),
		SlimArms:    slim,
	}
	if capeURL != "" {
		if capeBytes, err := s.mojang.DownloadTexture(capeURL); err == nil {
			look.CapeDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(capeBytes)
		}
	}
	return look, nil
}

// SaveActiveLookPreset створює пресет з поточного вигляду власного акаунта.
func (s *Service) SaveActiveLookPreset(accountID, name string) (model.SkinPreset, error) {
	account, err := s.refresh(accountID)
	if err != nil {
		return model.SkinPreset{}, err
	}
	if !account.IsLicensed || account.AccessToken == "" {
		return model.SkinPreset{}, errors.New("wardrobe: creating a preset requires a licensed Microsoft account")
	}

	skinURL, capeURL, slim, err := s.mojang.FetchOwnActiveTextures(account.AccessToken)
	if err != nil {
		return model.SkinPreset{}, err
	}
	if skinURL == "" {
		return model.SkinPreset{}, errors.New("wardrobe: account has no custom skin")
	}

	skinBytes, err := s.mojang.DownloadTexture(skinURL)
	if err != nil {
		return model.SkinPreset{}, err
	}
	skinPath, err := s.writeTexture("skin", skinBytes)
	if err != nil {
		return model.SkinPreset{}, err
	}

	if name == "" {
		name = account.Username
	}
	preset := model.SkinPreset{
		Name:       name,
		SkinPath:   skinPath,
		SlimArms:   slim,
		Source:     "mojang-copy",
		SourceNick: account.Username,
	}

	if capeURL != "" {
		if capeBytes, err := s.mojang.DownloadTexture(capeURL); err == nil {
			if capePath, err := s.writeTexture("cape", capeBytes); err == nil {
				preset.CapePath = capePath
				preset.CapeURL = capeURL
			}
		}
	}

	return s.store.Save(account.Username, preset)
}

// writeTexture зберігає PNG у ~/.shaurma/skins/{sha256}.png.
func (s *Service) writeTexture(kind string, data []byte) (string, error) {
	if err := os.MkdirAll(s.skinsDir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	name := kind + "-" + hex.EncodeToString(sum[:8]) + ".png"
	path := filepath.Join(s.skinsDir, name)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// TextureDataURL читає PNG з диска і повертає data URL для показу у фронтенді.
func (s *Service) TextureDataURL(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Size() > maxTextureBytes {
		return "", errors.New("wardrobe: texture file is too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if imagemime.Sniff(data) == "" {
		return "", errors.New("wardrobe: not an image")
	}
	return imagemime.DataURL(data, path), nil
}

// maxTextureBytes — найбільший файл текстури чи іконки, який можна прочитати з диска.
const maxTextureBytes = 16 << 20

// CapeDataURL завантажує плащ за Mojang-CDN URL і повертає data URL для превʼю на 3D-моделі в редакторі.
func (s *Service) CapeDataURL(capeURL string) (string, error) {
	if capeURL == "" {
		return "", errors.New("wardrobe: empty cape url")
	}
	data, err := s.mojang.DownloadTexture(capeURL)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
}

// RemoteSkinDataURL завантажує довільну текстуру скіна за Mojang-CDN URL.
func (s *Service) RemoteSkinDataURL(skinURL string) (string, error) {
	if skinURL == "" {
		return "", errors.New("wardrobe: empty skin url")
	}
	data, err := s.mojang.DownloadTexture(skinURL)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
}

// SetPresetCapeSystem задає пресету систему плаща.
func (s *Service) SetPresetCapeSystem(username, presetID, system, shaurmaCapeID string) (model.SkinPreset, error) {
	if system != "mojang" && system != "shaurma" {
		return model.SkinPreset{}, errors.New("wardrobe: unknown cape system")
	}
	if len(shaurmaCapeID) > 32 {
		return model.SkinPreset{}, errors.New("wardrobe: bad cape id")
	}
	for _, p := range s.store.List(username) {
		if p.ID != presetID {
			continue
		}
		p.CapeSystem = system
		p.ShaurmaCapeID = ""
		if system == "shaurma" {
			p.ShaurmaCapeID = shaurmaCapeID
		}
		return s.store.Save(username, p)
	}
	return model.SkinPreset{}, errors.New("wardrobe: preset not found")
}
