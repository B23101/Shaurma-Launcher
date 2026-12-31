package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/localhttp"
	"shaurma-launcher-backend/internal/mascot"
)

const mascotRoute = "/mascot/"

var mascotStore struct {
	once sync.Once
	s    *mascot.Store
}

func (a *App) mascots() *mascot.Store {
	mascotStore.once.Do(func() { mascotStore.s = &mascot.Store{Dir: filepath.Join(a.cfg.Dir(), "mascots")} })
	return mascotStore.s
}

// MascotView — бібліотека талісманів і адреса, за якою віддаються їхні файли.
type MascotView struct {
	mascot.State
	Base string `json:"base"`
}

func (a *App) mascotView(st mascot.State, err error) (MascotView, error) {
	v := MascotView{State: st}
	if err != nil {
		return v, err
	}
	if a.GetModIconBase() != "" {
		v.Base = "http://127.0.0.1:" + strconv.Itoa(modIconSrv.port) + mascotRoute + modIconSrv.token + "/"
	}
	return v, nil
}

func (a *App) mascotChanged(st mascot.State, err error) (MascotView, error) {
	v, err := a.mascotView(st, err)
	if err == nil {
		a.emit("mascot:changed", v)
	}
	return v, err
}

// GetMascots — талісмани сторінки збірок.
func (a *App) GetMascots() (MascotView, error) { return a.mascotView(a.mascots().Get()) }

func (a *App) SaveMascotSettings(s mascot.Settings) (MascotView, error) {
	return a.mascotChanged(a.mascots().SaveSettings(s))
}

func dataURLBytes(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	head, body, ok := strings.Cut(s, ",")
	if !ok || !strings.HasPrefix(head, "data:image/") || !strings.HasSuffix(head, ";base64") {
		return nil, errors.New("картинка не читається")
	}
	return base64.StdEncoding.DecodeString(body)
}

// SaveMascotCharacter створює чи оновлює персонажа. skin і cape — data URL; порожній skin лишає попередній.
func (a *App) SaveMascotCharacter(it mascot.Item, skin, cape string, dropCape bool) (MascotView, error) {
	s, err := dataURLBytes(skin)
	if err != nil {
		return MascotView{}, err
	}
	c, err := dataURLBytes(cape)
	if err != nil {
		return MascotView{}, err
	}
	return a.mascotChanged(a.mascots().SaveCharacter(it, s, c, dropCape))
}

// PickMascotFile — вибір картинки або моделі; "" — скасовано.
func (a *App) PickMascotFile() string {
	return bridgeDialogOpenFile("Картинка або 3D-модель", false, map[string][]string{
		"PNG, JPG, GIF, WebP, GLB, glTF": {"png", "jpg", "jpeg", "gif", "webp", "glb", "gltf"},
	})
}

func (a *App) AddMascotFile(path string) (MascotView, error) {
	return a.mascotChanged(a.mascots().AddFile(path))
}

func (a *App) EditMascot(it mascot.Item) (MascotView, error) {
	return a.mascotChanged(a.mascots().Edit(it))
}

func (a *App) DeleteMascot(id string) (MascotView, error) {
	return a.mascotChanged(a.mascots().Delete(id))
}

func (a *App) serveMascot(w http.ResponseWriter, r *http.Request, token string, port int) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	got, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, mascotRoute), "/")
	if !localhttp.HostAllowed(r.Host, port) || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	path := a.mascots().Path(name)
	if path == "" {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	// Сторінка читає файл запитом і малює його в WebGL, тож потрібен дозвіл іншому джерелу; адресу захищає ключ.
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	switch strings.ToLower(filepath.Ext(name)) {
	case ".glb":
		h.Set("Content-Type", "model/gltf-binary")
	case ".gltf":
		h.Set("Content-Type", "model/gltf+json")
	}
	http.ServeFile(w, r, path)
}

// SaveMascotPicture зберігає намальований кадр (data URL) туди, куди вибере гравець; "" — скасовано.
func (a *App) SaveMascotPicture(picture, name string) (string, error) {
	data, err := dataURLBytes(picture)
	if err != nil || len(data) == 0 || len(data) > 64<<20 {
		return "", errors.New("картинка не читається")
	}
	name = strings.TrimSpace(skinFileNameRE.ReplaceAllString(name, ""))
	if name == "" {
		name = "mascot"
	}
	path := bridgeDialogSaveFile("Зберегти картинку", name+".png", map[string][]string{"PNG (*.png)": {"png"}})
	if path == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		path += ".png"
	}
	return path, os.WriteFile(path, data, 0o644)
}

// AskMascot — вільна відповідь персонажа. Без дозволу в налаштуваннях талісмана запит нікуди не йде.
func (a *App) AskMascot(ask ai.CompanionAsk) (ai.CompanionReply, error) {
	st, err := a.mascots().Get()
	if err != nil {
		return ai.CompanionReply{}, err
	}
	if !st.Settings.AI {
		return ai.CompanionReply{}, errors.New("відповіді ШІ вимкнено")
	}
	if len(ask.Talk) == 0 {
		return ai.CompanionReply{}, errors.New("порожнє повідомлення")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return a.groqClient().CompanionReply(ctx, ask)
}
