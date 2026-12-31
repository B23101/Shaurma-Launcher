package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/skinproxy"
	"shaurma-launcher-backend/internal/ttlcache"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/wardrobe"
)

// ShaurmaCape — плащ із каталогу, яким володіє акаунт.
type ShaurmaCape struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Texture string `json:"texture"`
}

// ShaurmaCapes — стан плащів акаунта.
type ShaurmaCapes struct {
	Licensed bool          `json:"licensed"`
	Source   string        `json:"source"`
	Active   string        `json:"active"`
	Capes    []ShaurmaCape `json:"capes"`
}

// CapeRedeemResult — результат активації коду.
type CapeRedeemResult struct {
	Result        string       `json:"result"`
	RetryAfterSec int          `json:"retryAfterSec,omitempty"`
	Cape          *ShaurmaCape `json:"cape,omitempty"`
}

var capeHashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

type capeAPIError struct {
	OK            bool   `json:"ok"`
	Error         string `json:"error"`
	RetryAfterSec int    `json:"retryAfterSec"`
}

// capesLauncherID — акаунт Шаурми, від імені якого йдуть запити плащів.
func (a *App) capesLauncherID(accountID string) (string, error) {
	if accountID != "" {
		if _, ok := a.shaurmaCell(accountID); ok {
			return accountID, nil
		}
		if acc := a.accountByID(accountID); acc.ID != "" && acc.ID != a.cfg.ActiveAccount().ID {
			return "", errors.New("у цього акаунта немає акаунта Шаурми — плащі Шаурми недоступні")
		}
	}
	return a.activeShaurmaID()
}

func (a *App) capesCallFor(accountID, method, path string, body any, out any) (int, capeAPIError, error) {
	id, err := a.capesLauncherID(accountID)
	if err != nil {
		return 0, capeAPIError{}, err
	}
	var raw []byte
	if body != nil {
		if raw, err = json.Marshal(body); err != nil {
			return 0, capeAPIError{}, err
		}
	}
	resp, err := a.shaurmaRequest(id, method, path, raw)
	if err != nil {
		return 0, capeAPIError{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, capeAPIError{}, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp.StatusCode, capeAPIError{OK: true}, json.Unmarshal(data, out)
	}
	var e capeAPIError
	_ = json.Unmarshal(data, &e)
	if e.Error == "" {
		e.Error = fmt.Sprintf("http_%d", resp.StatusCode)
	}
	return resp.StatusCode, e, nil
}

func capeErr(e capeAPIError) error { return errors.New("capes:" + e.Error) }

// GetShaurmaCapes — плащі Шаурми активного акаунта (з превʼю) і поточний вибір.
func (a *App) GetShaurmaCapes() (ShaurmaCapes, error) { return a.GetShaurmaCapesFor("") }

// GetShaurmaCapesFor — плащі Шаурми конкретного акаунта лаунчера.
func (a *App) GetShaurmaCapesFor(accountID string) (ShaurmaCapes, error) {
	var in struct {
		Licensed bool   `json:"licensed"`
		Source   string `json:"source"`
		Active   string `json:"active"`
		Capes    []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Kind        string `json:"kind"`
			TextureHash string `json:"textureHash"`
		} `json:"capes"`
	}
	_, e, err := a.capesCallFor(accountID, http.MethodGet, "/api/capes", nil, &in)
	if err != nil {
		return ShaurmaCapes{}, err
	}
	if !e.OK {
		return ShaurmaCapes{}, capeErr(e)
	}
	out := ShaurmaCapes{Licensed: in.Licensed, Source: in.Source, Active: in.Active, Capes: []ShaurmaCape{}}
	var wg sync.WaitGroup
	out.Capes = make([]ShaurmaCape, len(in.Capes))
	for i, c := range in.Capes {
		out.Capes[i] = ShaurmaCape{ID: c.ID, Title: c.Title, Kind: c.Kind}
		wg.Add(1)
		go func(i int, hash string) {
			defer crashguard.Recover("GetShaurmaCapesFor")
			defer wg.Done()
			out.Capes[i].Texture = a.capeTextureDataURL(hash)
		}(i, c.TextureHash)
	}
	wg.Wait()
	return out, nil
}

// GetNewShaurmaCapes — плащі, які видали активному акаунту, а лаунчер ще не показав.
func (a *App) GetNewShaurmaCapes() ([]ShaurmaCape, error) {
	var in struct {
		Capes []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Kind        string `json:"kind"`
			TextureHash string `json:"textureHash"`
		} `json:"capes"`
	}
	_, e, err := a.capesCallFor("", http.MethodGet, "/api/capes/new", nil, &in)
	if err != nil {
		return nil, err
	}
	if !e.OK {
		return nil, capeErr(e)
	}
	out := make([]ShaurmaCape, 0, len(in.Capes))
	for _, c := range in.Capes {
		out = append(out, ShaurmaCape{ID: c.ID, Title: c.Title, Kind: c.Kind, Texture: a.capeTextureDataURL(c.TextureHash)})
	}
	return out, nil
}

// MarkShaurmaCapesSeen — гравець побачив нові плащі: більше про них не сповіщати на жодному його ПК.
func (a *App) MarkShaurmaCapesSeen(ids []string) error {
	var out map[string]any
	_, e, err := a.capesCallFor("", http.MethodPost, "/api/capes/seen", map[string][]string{"ids": ids}, &out)
	if err == nil && !e.OK {
		err = capeErr(e)
	}
	return err
}

// SelectShaurmaCape — що показувати в грі: source mojang|shaurma, capeID "" = без плаща Шаурми.
func (a *App) SelectShaurmaCape(source, capeID string) error {
	return a.SelectShaurmaCapeFor("", source, capeID)
}

// SelectShaurmaCapeFor — вибір плаща (mojang|shaurma) для конкретного акаунта лаунчера.
func (a *App) SelectShaurmaCapeFor(accountID, source, capeID string) error {
	var out map[string]any
	_, e, err := a.capesCallFor(accountID, http.MethodPost, "/api/capes/select", map[string]string{"source": source, "capeId": capeID}, &out)
	if err != nil {
		return err
	}
	if !e.OK {
		return capeErr(e)
	}
	invalidateGameCapes()
	a.emit("capes:changed", nil)
	return nil
}

// RedeemShaurmaCape — активувати ключ або промокод (активний акаунт).
func (a *App) RedeemShaurmaCape(code string) (CapeRedeemResult, error) {
	return a.RedeemShaurmaCapeFor("", code)
}

// RedeemShaurmaCapeFor — активувати код на конкретному акаунті лаунчера.
func (a *App) RedeemShaurmaCapeFor(accountID, code string) (CapeRedeemResult, error) {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 80 {
		return CapeRedeemResult{Result: "bad_format"}, nil
	}
	var in struct {
		Result string `json:"result"`
		Cape   struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Kind        string `json:"kind"`
			TextureHash string `json:"textureHash"`
		} `json:"cape"`
	}
	_, e, err := a.capesCallFor(accountID, http.MethodPost, "/api/capes/redeem", map[string]string{"code": code}, &in)
	if err != nil {
		return CapeRedeemResult{}, err
	}
	if !e.OK {
		switch e.Error {
		case "invalid", "already_owned", "already_redeemed", "too_many_attempts", "bad_format":
			return CapeRedeemResult{Result: e.Error, RetryAfterSec: e.RetryAfterSec}, nil
		}
		return CapeRedeemResult{}, capeErr(e)
	}
	c := &ShaurmaCape{ID: in.Cape.ID, Title: in.Cape.Title, Kind: in.Cape.Kind, Texture: a.capeTextureDataURL(in.Cape.TextureHash)}
	a.emit("capes:changed", nil)
	return CapeRedeemResult{Result: "granted", Cape: c}, nil
}

// capeTextureDataURL — PNG плаща як data URL.
func (a *App) capeTextureDataURL(hash string) string {
	if !capeHashRE.MatchString(hash) {
		return ""
	}
	dir := filepath.Join(a.cfg.CacheDir(), "capes")
	p := filepath.Join(dir, hash+".png")
	ok := func(b []byte) bool {
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:]) == hash
	}
	if b, err := os.ReadFile(p); err == nil && ok(b) {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
	}
	resp, err := a.skinRequest(http.MethodGet, "/api/yggdrasil/texture/"+hash+".png", nil)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 600<<10))
	if err != nil || !ok(b) {
		return ""
	}
	if os.MkdirAll(dir, 0o755) == nil {
		_ = os.WriteFile(p, b, 0o644)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}

// SetWardrobePresetCape — система плаща пресету.
func (a *App) SetWardrobePresetCape(accountID, presetID, system, shaurmaCapeID string) (model.SkinPreset, error) {
	if system != "mojang" && system != "shaurma" {
		return model.SkinPreset{}, errors.New("невідома система плаща")
	}
	acc, err := a.refreshAccountForWardrobe(accountID)
	if err != nil {
		return model.SkinPreset{}, err
	}
	return a.wardrobe.SetPresetCapeSystem(acc.Username, presetID, system, shaurmaCapeID)
}

// applyPresetCape застосовує вибір плаща пресету (mojang|shaurma) на акаунт.
func (a *App) applyPresetCape(accountID string, p model.SkinPreset) error {
	if p.CapeSystem == "" {
		return nil
	}
	return a.SelectShaurmaCapeFor(accountID, p.CapeSystem, p.ShaurmaCapeID)
}

var capeTextureURLRE = regexp.MustCompile(`/texture/([0-9a-f]{64})\.png$`)

type gameCape struct {
	mode string
	data string
}

// gameCapeCache — плащ гравця, як його бачить гра (за UUID), на 20 секунд.
var gameCapeCache = ttlcache.New[string, gameCape](20*time.Second, 2000)

// gameProfileCape читає профіль гравця з вузла (як гра) і повертає режим і плащ Шаурми.
func (a *App) gameProfileCape(uuidHex string) (gameCape, bool) {
	uuidHex = skinproxy.NormalizeUUID(uuidHex)
	if uuidHex == "" {
		return gameCape{}, false
	}
	if c, ok := gameCapeCache.Get(uuidHex); ok {
		return c, true
	}
	resp, err := a.skinRequest(http.MethodGet, "/api/yggdrasil/sessionserver/session/minecraft/profile/"+uuidHex, nil)
	if err != nil {
		return gameCape{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return gameCape{}, false
	}
	var prof skinproxy.Profile
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&prof) != nil {
		return gameCape{}, false
	}
	c := gameCape{}
	capeHash := ""
	for _, pr := range prof.Properties {
		switch pr.Name {
		case "shaurma:cape":
			c.mode = pr.Value
		case "textures":
			if d := skinproxy.DecodeTextures(pr.Value); d != nil {
				var cape struct {
					URL string `json:"url"`
				}
				if raw, ok := d.Textures["CAPE"]; ok && json.Unmarshal(raw, &cape) == nil {
					if m := capeTextureURLRE.FindStringSubmatch(cape.URL); m != nil {
						capeHash = m[1]
					}
				}
			}
		}
	}
	if c.mode == "none" {
		c.mode = "shaurma"
	}
	if c.mode == "shaurma" && capeHash != "" {
		c.data = a.capeTextureDataURL(capeHash)
	}
	gameCapeCache.Set(uuidHex, c)
	return c, true
}

// invalidateGameCapes — після зміни вибору плаща моделі мають перечитати сервер одразу.
func invalidateGameCapes() {
	gameCapeCache.Clear()
}

// applyGameCape підставляє в вигляд плащ, який бачить гра.
func (a *App) applyGameCape(look *model.ActiveLook, uuidHex string, mojangCape func() string) {
	if look == nil {
		return
	}
	c, ok := a.gameProfileCape(uuidHex)
	if !ok {
		return
	}
	switch c.mode {
	case "shaurma":
		look.CapeDataURL = c.data
	case "mojang":
		if mojangCape != nil {
			look.CapeDataURL = mojangCape()
		}
	}
}

// accountGameUUID — UUID, під яким акаунт з'являється в грі (офлайн — UUIDv3 від ніка).
func accountGameUUID(acc model.Account) string {
	if u := skinproxy.NormalizeUUID(acc.UUID); u != "" && (acc.IsLicensed || acc.Type == "microsoft") {
		return u
	}
	if acc.Username == "" {
		return ""
	}
	return skinproxy.OfflineUUID(acc.Username)
}

// presetCapeMatcher — порівняння плаща пресету з тим, що зараз обрано на сервері Шаурми для акаунта.
func (a *App) presetCapeMatcher(accountID string) wardrobe.CapeMatcher {
	var in struct {
		Source string `json:"source"`
		Active string `json:"active"`
	}
	_, e, err := a.capesCallFor(accountID, http.MethodGet, "/api/capes", nil, &in)
	if err != nil || !e.OK {
		return nil
	}
	return capeMatcherFor(a.accountByID(accountID).IsLicensed, in.Source, in.Active)
}

// capeMatcherFor порівнює тип плаща пресету (Mojang чи Шаурма) і вибраний плащ Шаурми.
// Пресет ліцензійного акаунта без записаного типу має плащ Mojang.
func capeMatcherFor(licensed bool, source, active string) wardrobe.CapeMatcher {
	return func(p model.SkinPreset) (bool, bool) {
		system := p.CapeSystem
		if system == "" {
			if !licensed {
				return false, false
			}
			system = "mojang"
		}
		if source != system {
			return true, false
		}
		return true, system != "shaurma" || active == p.ShaurmaCapeID
	}
}
