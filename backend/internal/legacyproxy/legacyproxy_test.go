package legacyproxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func skinPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLegacyProxy(t *testing.T) {
	var joined map[string]string
	mojang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/profiles/minecraft/Notch":
			io.WriteString(w, `{"id":"069a79f444e94726a5befca90e38aaf5","name":"Notch"}`)
		case "/session/minecraft/profile/069a79f444e94726a5befca90e38aaf5":
			tex, _ := json.Marshal(map[string]any{"textures": map[string]any{
				"SKIN": map[string]string{"url": "http://textures.minecraft.net/texture/skin1"},
			}})
			io.WriteString(w, `{"properties":[{"name":"textures","value":"`+base64.StdEncoding.EncodeToString(tex)+`"}]}`)
		case "/texture/skin1":
			w.Write(skinPNG(t, 64, 64))
		case "/session/minecraft/join":
			json.NewDecoder(r.Body).Decode(&joined)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mojang.Close()
	mojangAPI, sessionAPI, textureHost = mojang.URL, mojang.URL, mojang.URL

	p, err := Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	proxyURL, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(p.Port()))
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	get := func(u string) (int, []byte) {
		resp, err := client.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	code, body := get("http://skins.minecraft.net/MinecraftSkins/Notch.png")
	if code != 200 {
		t.Fatalf("скін: HTTP %d", code)
	}
	img, err := png.Decode(bytes.NewReader(body))
	if err != nil || img.Bounds().Dx() != 64 || img.Bounds().Dy() != 32 {
		t.Fatalf("скін має бути 64×32: %v %v", img.Bounds(), err)
	}
	if code, _ := get("http://skins.minecraft.net/MinecraftSkins/Nobody_Here.png"); code != 404 {
		t.Fatalf("невідомий гравець: HTTP %d", code)
	}

	_, body = get("http://session.minecraft.net/game/joinserver.jsp?user=Notch&sessionId=token:abc:069a79f4-44e9-4726-a5be-fca90e38aaf5&serverId=-3f2a")
	if string(body) != "OK" || joined["accessToken"] != "abc" || joined["selectedProfile"] != "069a79f444e94726a5befca90e38aaf5" || joined["serverId"] != "-3f2a" {
		t.Fatalf("joinserver: %q %v", body, joined)
	}
	if _, body = get("http://session.minecraft.net/game/joinserver.jsp?sessionId=bad&serverId=x"); string(body) != "Bad login" {
		t.Fatalf("поганий sessionId: %q", body)
	}

	if code, body := get("http://s3.amazonaws.com/MinecraftResources/"); code != 200 || !bytes.Contains(body, []byte("ListBucketResult")) {
		t.Fatalf("ресурси: %d %s", code, body)
	}

	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "forwarded") }))
	defer other.Close()
	if code, body := get(other.URL + "/x"); code != 200 || string(body) != "forwarded" {
		t.Fatalf("пересилання: %d %s", code, body)
	}
}
