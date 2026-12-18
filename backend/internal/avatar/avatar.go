package avatar

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	sessionURL    = "https://sessionserver.mojang.com/session/minecraft/profile/%s"
	nameLookupURL = "https://api.mojang.com/users/profiles/minecraft/%s"
	cacheTTL      = 15 * time.Minute
	shaurmaTTL    = 3 * time.Minute
	nameTTL       = 30 * time.Minute
	// memoTTL — скільки голова в пам'яті вважається свіжою; старішу віддаємо одразу й оновлюємо у фоні.
	memoTTL = 2 * time.Minute

	mhfSteve = "c06f89064c8a49119c29ea1dbd1aab82"
)

var errNoSkin = errors.New("sessionserver: no skin texture")

type Service struct {
	cacheDir string
	client   *http.Client

	mu        sync.Mutex
	nameCache map[string]nameEntry

	shaurmaSkinResolver func(username string) (png []byte, found bool, err error)

	memo       map[string]memoEntry
	refreshing map[string]bool
	sem        chan struct{}
	onChange   func(uuid, username, head string)
}

type memoEntry struct {
	data string
	at   time.Time
}

type nameEntry struct {
	uuid string
	at   time.Time
}

// renderVersion збільшуємо, коли змінюється рендер голови.
const renderVersion = 2

type metaInfo struct {
	TextureURL string    `json:"textureUrl"`
	FetchedAt  time.Time `json:"fetchedAt"`
	Render     int       `json:"render"`
}

func NewService(cacheDir string) *Service {
	return &Service{
		cacheDir:  cacheDir,
		client:    &http.Client{Timeout: 15 * time.Second},
		nameCache:  map[string]nameEntry{},
		memo:       map[string]memoEntry{},
		refreshing: map[string]bool{},
		sem:        make(chan struct{}, 4),
	}
}

// OnChange — колбек, коли фонове оновлення знайшло нову голову (гравець змінив скін).
func (s *Service) OnChange(fn func(uuid, username, head string)) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func memoKey(uuid, username string, licensed bool) string {
	return fmt.Sprintf("%s|%s|%v", uuid, username, licensed)
}

// Head повертає data URL 2D-голови: одразу з пам'яті/диска, а застарілу оновлює у фоні.
func (s *Service) Head(uuid, username string, licensed bool) string {
	if s.cacheDir == "" {
		return ""
	}
	k := memoKey(uuid, username, licensed)
	s.mu.Lock()
	e, ok := s.memo[k]
	s.mu.Unlock()
	if ok {
		if time.Since(e.at) > memoTTL {
			s.refreshAsync(k, uuid, username, licensed, e.data)
		}
		return e.data
	}
	if stale := s.diskHead(uuid, username, licensed); stale != "" {
		s.remember(k, stale, time.Time{})
		s.refreshAsync(k, uuid, username, licensed, stale)
		return stale
	}
	h := s.headSlow(uuid, username, licensed)
	if h != "" {
		s.remember(k, h, time.Now())
	}
	return h
}

func (s *Service) remember(k, data string, at time.Time) {
	s.mu.Lock()
	if len(s.memo) > 2048 {
		s.memo = map[string]memoEntry{}
	}
	s.memo[k] = memoEntry{data: data, at: at}
	s.mu.Unlock()
}

func (s *Service) refreshAsync(k, uuid, username string, licensed bool, old string) {
	s.mu.Lock()
	if s.refreshing[k] {
		s.mu.Unlock()
		return
	}
	s.refreshing[k] = true
	s.mu.Unlock()
	go func() {
		s.sem <- struct{}{}
		h := s.headSlow(uuid, username, licensed)
		<-s.sem
		s.mu.Lock()
		delete(s.refreshing, k)
		cb := s.onChange
		s.mu.Unlock()
		if h == "" {
			s.remember(k, old, time.Now())
			return
		}
		s.remember(k, h, time.Now())
		if h != old && cb != nil {
			cb(uuid, username, h)
		}
	}()
}

// diskHead — будь-яка (навіть застаріла) голова з дискового кешу.
func (s *Service) diskHead(uuid, username string, licensed bool) string {
	var keys []string
	if !licensed || uuid == "" {
		if username != "" {
			keys = append(keys, "shaurma_"+username)
		}
		s.mu.Lock()
		if e, ok := s.nameCache[username]; ok && e.uuid != "" {
			keys = append(keys, e.uuid)
		}
		s.mu.Unlock()
	} else {
		keys = append(keys, uuid)
	}
	for _, k := range keys {
		if data, err := os.ReadFile(filepath.Join(s.cacheDir, k+".png")); err == nil && len(data) > 0 {
			return dataURL(data)
		}
	}
	return ""
}

// SetShaurmaSkinResolver вмикає видачу скінів з сервера Shaurma для НЕліцензійних акаунтів.
func (s *Service) SetShaurmaSkinResolver(resolver func(username string) (png []byte, found bool, err error)) {
	s.mu.Lock()
	s.shaurmaSkinResolver = resolver
	s.mu.Unlock()
}

// headSlow — повний шлях отримання голови (мережа + дисковий кеш).
func (s *Service) headSlow(uuid, username string, licensed bool) string {
	os.MkdirAll(s.cacheDir, 0o755)

	if !licensed || uuid == "" {
		s.mu.Lock()
		resolver := s.shaurmaSkinResolver
		s.mu.Unlock()
		if resolver != nil && username != "" {
			if head, ok := s.headFromShaurmaSkin(uuid, username, resolver); ok {
				return head
			}
		}
		if real := s.resolveName(username); real != "" {
			uuid = real
		} else {
			return s.defaultHead(uuid)
		}
	}

	pngPath := filepath.Join(s.cacheDir, uuid+".png")
	metaPath := filepath.Join(s.cacheDir, uuid+".json")

	meta, _ := s.readMeta(metaPath)

	if meta != nil && time.Since(meta.FetchedAt) < cacheTTL {
		if data, err := os.ReadFile(pngPath); err == nil {
			return dataURL(data)
		}
	}

	texURL, err := s.fetchTextureURL(uuid)
	if err != nil {
		if errors.Is(err, errNoSkin) {
			return s.defaultHead(uuid)
		}
		if data, e := os.ReadFile(pngPath); e == nil {
			return dataURL(data)
		}
		return ""
	}

	if meta != nil && meta.TextureURL == texURL {
		s.writeMeta(metaPath, metaInfo{TextureURL: texURL, FetchedAt: time.Now()})
		if data, e := os.ReadFile(pngPath); e == nil {
			return dataURL(data)
		}
	}

	head, err := s.renderHead(texURL)
	if err != nil {
		if data, e := os.ReadFile(pngPath); e == nil {
			return dataURL(data)
		}
		return ""
	}
	os.WriteFile(pngPath, head, 0o644)
	s.writeMeta(metaPath, metaInfo{TextureURL: texURL, FetchedAt: time.Now()})
	return dataURL(head)
}

// headFromShaurmaSkin — гілка Head() для скінів із власного сервера Shaurma.
func (s *Service) headFromShaurmaSkin(uuid, username string, resolver func(string) ([]byte, bool, error)) (string, bool) {
	cacheKey := "shaurma_" + username
	pngPath := filepath.Join(s.cacheDir, cacheKey+".png")
	metaPath := filepath.Join(s.cacheDir, cacheKey+".json")

	meta, _ := s.readMeta(metaPath)
	if meta != nil && time.Since(meta.FetchedAt) < shaurmaTTL {
		if data, err := os.ReadFile(pngPath); err == nil {
			return dataURL(data), true
		}
	}

	skinPNG, found, err := resolver(username)
	if err != nil || !found {
		if data, e := os.ReadFile(pngPath); e == nil {
			return dataURL(data), true
		}
		return "", false
	}

	head, err := s.renderHeadFromBytes(skinPNG)
	if err != nil {
		if data, e := os.ReadFile(pngPath); e == nil {
			return dataURL(data), true
		}
		return "", false
	}
	os.WriteFile(pngPath, head, 0o644)
	s.writeMeta(metaPath, metaInfo{TextureURL: cacheKey, FetchedAt: time.Now()})
	return dataURL(head), true
}

// resolveName пробує знайти реальний UUID за ніком на Mojang.
func (s *Service) resolveName(username string) string {
	if username == "" {
		return ""
	}

	s.mu.Lock()
	if e, ok := s.nameCache[username]; ok && time.Since(e.at) < nameTTL {
		s.mu.Unlock()
		return e.uuid
	}
	s.mu.Unlock()

	resp, err := s.client.Get(fmt.Sprintf(nameLookupURL, url.PathEscape(username)))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNoContent {
			s.mu.Lock()
			s.nameCache[username] = nameEntry{uuid: "", at: time.Now()}
			s.mu.Unlock()
		}
		return ""
	}

	var r struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return ""
	}
	real := formatUUID(r.ID)
	s.mu.Lock()
	s.nameCache[username] = nameEntry{uuid: real, at: time.Now()}
	s.mu.Unlock()
	return real
}

// defaultHead рендерить дефолтну голову з реального скіна Mojang (MHF_Steve).
func (s *Service) defaultHead(uuid string) string {
	key := "_default_steve"
	if s.isAlexModel(uuid) {
		key = "_default_alex"
	}
	pngPath := filepath.Join(s.cacheDir, key+".png")
	metaPath := filepath.Join(s.cacheDir, key+".json")

	meta, _ := s.readMeta(metaPath)
	if meta != nil && time.Since(meta.FetchedAt) < cacheTTL {
		if data, err := os.ReadFile(pngPath); err == nil {
			return dataURL(data)
		}
	}

	texURL, err := s.fetchTextureURL(mhfSteve)
	if err != nil {
		return ""
	}
	head, err := s.renderHead(texURL)
	if err != nil {
		return ""
	}
	os.WriteFile(pngPath, head, 0o644)
	s.writeMeta(metaPath, metaInfo{TextureURL: texURL, FetchedAt: time.Now()})
	return dataURL(head)
}

// Invalidate видаляє закешовану голову акаунта (PNG + метадані).
func (s *Service) Invalidate(uuid, username string) {
	if s.cacheDir == "" {
		return
	}
	s.mu.Lock()
	for k := range s.memo {
		if (uuid != "" && strings.HasPrefix(k, uuid+"|")) || (username != "" && strings.Contains(k, "|"+username+"|")) {
			delete(s.memo, k)
		}
	}
	s.mu.Unlock()
	if uuid != "" {
		os.Remove(filepath.Join(s.cacheDir, uuid+".png"))
		os.Remove(filepath.Join(s.cacheDir, uuid+".json"))
	}
	if username != "" {
		key := "shaurma_" + username
		os.Remove(filepath.Join(s.cacheDir, key+".png"))
		os.Remove(filepath.Join(s.cacheDir, key+".json"))
	}
}

// isAlexModel — наближення Java String.hashCode для UUID: непарний хеш → slim (Алекс).
func (s *Service) isAlexModel(uuid string) bool {
	if uuid == "" {
		return false
	}
	h := 0
	for _, c := range uuid {
		h = (31*h + int(c)) & 0x7fffffff
	}
	return h&1 == 1
}

func formatUUID(id string) string {
	if len(id) != 32 {
		return id
	}
	return id[0:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:32]
}

func dataURL(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

func (s *Service) readMeta(path string) (*metaInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m metaInfo
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m.Render != renderVersion {
		return nil, errors.New("avatar: stale render version")
	}
	return &m, nil
}

func (s *Service) writeMeta(path string, m metaInfo) {
	m.Render = renderVersion
	data, _ := json.Marshal(m)
	os.WriteFile(path, data, 0o644)
}

type sessionResponse struct {
	Properties []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"properties"`
}

type texturePayload struct {
	Textures struct {
		SKIN struct {
			URL string `json:"url"`
		} `json:"SKIN"`
	} `json:"textures"`
}

func (s *Service) fetchTextureURL(uuid string) (string, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf(sessionURL, uuid), nil)
	if err != nil {
		return "", err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("sessionserver: " + resp.Status)
	}

	var sr sessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return "", err
	}
	for _, p := range sr.Properties {
		if p.Name != "textures" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(p.Value)
		if err != nil {
			continue
		}
		var tp texturePayload
		if err := json.Unmarshal(raw, &tp); err != nil {
			continue
		}
		if tp.Textures.SKIN.URL != "" {
			return tp.Textures.SKIN.URL, nil
		}
	}
	return "", errNoSkin
}

func (s *Service) renderHead(texURL string) ([]byte, error) {
	req, err := http.NewRequest("GET", texURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("skin download: " + resp.Status)
	}
	skinData, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return s.renderHeadFromBytes(skinData)
}

func (s *Service) renderHeadFromBytes(skinData []byte) ([]byte, error) {
	skin, _, err := image.Decode(bytes.NewReader(skinData))
	if err != nil {
		return nil, err
	}

	b := skin.Bounds()
	if b.Dx() < 64 || b.Dy() < 32 {
		return nil, errors.New("skin: unexpected size")
	}
	useHat := hatLayerUsed(skin)

	out := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			f := nrgbaAt(skin, b.Min.X+8+x, b.Min.Y+8+y)
			r, g, bl := int(f.R), int(f.G), int(f.B)
			if useHat {
				if h := nrgbaAt(skin, b.Min.X+40+x, b.Min.Y+8+y); h.A > 0 {
					a := int(h.A)
					r = (int(h.R)*a + r*(255-a) + 127) / 255
					g = (int(h.G)*a + g*(255-a) + 127) / 255
					bl = (int(h.B)*a + bl*(255-a) + 127) / 255
				}
			}
			c := color.RGBA{R: uint8(r), G: uint8(g), B: uint8(bl), A: 255}
			for dy := 0; dy < 8; dy++ {
				for dx := 0; dx < 8; dx++ {
					out.SetRGBA(x*8+dx, y*8+dy, c)
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// nrgbaAt — піксель у НЕпремультиплікованому вигляді.
func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// hatLayerUsed повторює поведінку гри для другого шару голови.
func hatLayerUsed(skin image.Image) bool {
	b := skin.Bounds()
	if b.Dy() != 32 {
		return true
	}
	for y := 0; y < 32; y++ {
		for x := 32; x < 64; x++ {
			if nrgbaAt(skin, b.Min.X+x, b.Min.Y+y).A < 128 {
				return true
			}
		}
	}
	return false
}
