package selfupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shaurma-trust"
)

// release — фейковий реліз GitHub і сервер сигналу.
type release struct {
	files  map[string][]byte
	signal string // відповідь сервера; порожня — сервер недоступний
	hits   []string
}

func file(name, platform, role string, data []byte) trust.File {
	sum := sha256.Sum256(data)
	return trust.File{Name: name, Platform: platform, Role: role, Path: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

func setup(t *testing.T) (*release, *Client) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	pkg, backend, front := bytes.Repeat([]byte("flatpak"), 5000), []byte("new backend"), []byte("same frontend")
	r := &release{files: map[string][]byte{"L.flatpak": pkg, "backend.dll": backend, "frontend.zip": front},
		signal: `{"version":"2.9.0","tag":"v2.9.0","rollout":"now"}`}
	now := time.Now().UTC()
	m, _ := json.Marshal(trust.Manifest{V: 2, Channel: "stable", Version: "2.9.0", Tag: "v2.9.0", IssuedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour),
		Authenticode: "waived", AuthenticodeReason: "test", KeyID: "release-1", Files: []trust.File{
			file("L.flatpak", "linux-amd64", trust.FileOther, pkg),
			file("backend.dll", "windows-amd64", trust.FileBackend, backend),
			file("frontend.zip", "windows-amd64", trust.FileFrontend, front),
		}})
	r.files[trust.ManifestAsset] = m
	r.files[trust.ManifestAsset+trust.SigSuffix] = []byte(trust.Sign(priv, trust.ContextManifest, m))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/v1/update/check" {
			if r.signal == "" {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(r.signal))
			return
		}
		r.hits = append(r.hits, path.Base(q.URL.Path)+q.Header.Get("Range"))
		data, ok := r.files[path.Base(q.URL.Path)]
		if !ok {
			http.NotFound(w, q)
			return
		}
		http.ServeContent(w, q, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	tr := http.DefaultTransport.(*http.Transport)
	prev := tr.TLSClientConfig
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // лише сервер тесту
	t.Cleanup(func() { tr.TLSClientConfig = prev })
	ks := &trust.Keyset{V: 1, Version: 1, Keys: []trust.KeyEntry{{KID: "release-1", Role: trust.RoleRelease, Alg: trust.AlgEd25519, Pub: base64.StdEncoding.EncodeToString(pub)}},
		Sources: trust.Sources{Repo: "o/r", SignalURL: srv.URL}}
	return r, &Client{Dir: t.TempDir(), Current: "2.8.0", Platform: "linux-amd64", Flatpak: true, github: srv.URL,
		Keyset: func() (*trust.Keyset, error) { return ks, nil }}
}

func TestCheckAndDownloadFlatpak(t *testing.T) {
	r, c := setup(t)
	u, err := c.Check(context.Background(), "stable")
	if err != nil || u == nil || u.Version != "2.9.0" || len(u.files) != 1 || u.Size != int64(len(r.files["L.flatpak"])) {
		t.Fatalf("оновлення: %+v %v", u, err)
	}
	dest := c.cachePath(u.files[0])
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest+".part", r.files["L.flatpak"][:100], 0o644); err != nil {
		t.Fatal(err)
	}
	var last int64
	if err := c.Download(context.Background(), u, func(done, _ int64) { last = done }); err != nil {
		t.Fatal(err)
	}
	if last != u.Size || !c.Ready(u) || !strings.Contains(strings.Join(r.hits, " "), "L.flatpakbytes=100-") {
		t.Fatalf("прогрес %d, запити %v", last, r.hits)
	}
	before := len(r.hits)
	if err := c.Download(context.Background(), u, func(int64, int64) {}); err != nil || len(r.hits) != before {
		t.Fatalf("готовий файл завантажено вдруге: %v", err)
	}
}

func TestCheckSkipsInstalledFiles(t *testing.T) {
	r, c := setup(t)
	c.Platform, c.Flatpak = "windows-amd64", false
	sum := sha256.Sum256(r.files["frontend.zip"])
	local := `{"version":"2.8.0","components":[{"path":"frontend.zip","sha256":"` + hex.EncodeToString(sum[:]) + `"}]}`
	if err := os.WriteFile(filepath.Join(c.Dir, "launcher-version.json"), []byte("\uFEFF"+local), 0o644); err != nil {
		t.Fatal(err)
	}
	r.signal = "" // без сервера версія береться з останнього релізу
	u, err := c.Check(context.Background(), "stable")
	if err != nil || u == nil || len(u.files) != 1 || u.files[0].Name != "backend.dll" {
		t.Fatalf("%+v %v", u, err)
	}
}

func TestDownloadRejectsForeignFile(t *testing.T) {
	r, c := setup(t)
	u, err := c.Check(context.Background(), "stable")
	if err != nil {
		t.Fatal(err)
	}
	r.files["L.flatpak"] = bytes.Repeat([]byte("changed"), 5000)
	if err := c.Download(context.Background(), u, func(int64, int64) {}); err == nil || c.Ready(u) {
		t.Fatalf("файл з іншим вмістом прийнято: %v", err)
	}
}

func TestCheckNoUpdate(t *testing.T) {
	_, c := setup(t)
	c.Current = "2.9.0"
	if u, err := c.Check(context.Background(), "stable"); u != nil || err != nil {
		t.Fatalf("%+v %v", u, err)
	}
}
