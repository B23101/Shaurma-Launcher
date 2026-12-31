package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type memFile struct {
	Object
	parent  string
	data    []byte
	trashed bool
}

type memDrive struct {
	mu        sync.Mutex
	files     map[string]*memFile
	seq       int
	limit     int64
	uploads   int
	downloads int
	failName  string // заливка файлу з таким суфіксом обривається
}

func newMem() *memDrive { return &memDrive{files: map[string]*memFile{}} }

func (m *memDrive) add(parent, name string, data []byte) *memFile {
	m.seq++
	f := &memFile{Object: Object{ID: "f" + strconv.Itoa(m.seq), Name: name, Size: int64(len(data)),
		Modified: time.Now().Add(time.Duration(m.seq) * time.Microsecond)}, parent: parent, data: data}
	m.files[f.ID] = f
	return f
}

func (m *memDrive) List(_ context.Context, parent string) ([]Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Object
	for _, f := range m.files {
		if f.parent == parent && !f.trashed {
			out = append(out, f.Object)
		}
	}
	return out, nil
}

func (m *memDrive) Mkdir(_ context.Context, parent, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.add(parent, name, nil).ID, nil
}

func (m *memDrive) Upload(_ context.Context, parent, name, id string, data io.ReaderAt, size int64) (Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failName != "" && strings.HasSuffix(name, m.failName) {
		return Object{}, fmt.Errorf("обрив")
	}
	buf, err := io.ReadAll(io.NewSectionReader(data, 0, size))
	if err != nil {
		return Object{}, err
	}
	m.uploads++
	if id != "" {
		f := m.files[id]
		f.data, f.Size, f.Modified = buf, size, time.Now()
		return f.Object, nil
	}
	return m.add(parent, name, buf).Object, nil
}

func (m *memDrive) Download(_ context.Context, id string, off, n int64) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.downloads++
	f := m.files[id]
	if f == nil || f.trashed {
		return nil, ErrNotFound
	}
	data := f.data[off:]
	if n >= 0 {
		data = data[:n]
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (m *memDrive) Trash(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[id].trashed = true
	return nil
}

func (m *memDrive) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, id)
	return nil
}

func (m *memDrive) Quota(context.Context) (Quota, error) { return Quota{Limit: m.limit}, nil }

func items(t *testing.T, files map[string]string) []Item {
	t.Helper()
	var out []Item
	for _, p := range sortedKeys(files) {
		out = append(out, Item{Path: p, Data: []byte(files[p])})
	}
	if err := Hash(context.Background(), out); err != nil {
		t.Fatal(err)
	}
	return out
}

func push(t *testing.T, r *Repo, id, device, parent string, files map[string]string) *Snapshot {
	t.Helper()
	s, err := r.Push(context.Background(), PushRequest{CloudID: id, Kind: KindBuild, Name: "Pack", Device: device,
		DeviceName: device, Parent: parent, Selection: Selection{Included: []string{"mods", "config"}}, Items: items(t, files)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func openRepo(t *testing.T, d Drive) *Repo {
	t.Helper()
	r, err := Open(context.Background(), d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPushRestoreIncremental(t *testing.T) {
	ctx, mem := context.Background(), newMem()
	r := openRepo(t, mem)
	big := strings.Repeat("x", bigFile+1)
	files := map[string]string{"mods/a.jar": big, "config/a.json": "1", "config/b.json": "1"}
	first := push(t, r, "b-1", "pc", "", files)

	before := mem.uploads
	files["config/a.json"] = "2"
	push(t, r, "b-1", "pc", first.ID, files)
	// пакет, індекс, знімок, голова, meta
	if got := mem.uploads - before; got != 5 {
		t.Fatalf("друга копія залила %d файлів", got)
	}

	other := openRepo(t, mem)
	head, err := other.Latest(ctx, "b-1")
	if err != nil || head == nil {
		t.Fatal(err)
	}
	s, err := other.Snapshot(ctx, "b-1", head.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range s.Files {
		dest := filepath.Join(dir, f.Path)
		if err := other.Fetch(ctx, f, dest); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(dest); string(got) != files[f.Path] {
			t.Fatalf("%s відновлено неправильно", f.Path)
		}
	}
	builds, err := other.Builds(ctx)
	if err != nil || len(builds) != 1 || builds[0].Name != "Pack" {
		t.Fatal(builds, err)
	}
}

func TestInterruptedPushKeepsOldHead(t *testing.T) {
	ctx, mem := context.Background(), newMem()
	r := openRepo(t, mem)
	first := push(t, r, "b-1", "pc", "", map[string]string{"config/a": "1"})
	mem.failName = ".json.zst"
	_, err := r.Push(ctx, PushRequest{CloudID: "b-1", Kind: KindBuild, Device: "pc", Items: items(t, map[string]string{"config/a": "2"})}, nil)
	if err == nil {
		t.Fatal("очікувався обрив")
	}
	head, err := r.Latest(ctx, "b-1")
	if err != nil || head.Snapshot != first.ID {
		t.Fatal("голова зрушила", err)
	}
}

func TestQuota(t *testing.T) {
	mem := newMem()
	r := openRepo(t, mem)
	mem.limit = 3
	_, err := r.Push(context.Background(), PushRequest{CloudID: "b-1", Device: "pc", Items: items(t, map[string]string{"config/a": "12345"})}, nil)
	if err != ErrQuota {
		t.Fatal(err)
	}
}

func TestMergeThreeWay(t *testing.T) {
	h := func(s string) string { return HashBytes([]byte(s)) }
	base := map[string]string{"config/take": h("1"), "config/keep": h("1"), "config/both": h("1"), "config/gone": h("1"),
		"config/clash": h("1"), "saves/w": h("1")}
	local := map[string]string{"config/take": h("1"), "config/keep": h("2"), "config/both": h("3"), "config/gone": h("1"),
		"config/clash": h("2"), "saves/w": h("1")}
	remote := &Snapshot{Selection: Selection{Included: []string{"config"}}}
	for p, v := range map[string]string{"config/take": "2", "config/keep": "1", "config/both": "3", "config/clash": "3", "config/new": "1"} {
		remote.Files = append(remote.Files, File{Path: p, Hash: h(v)})
	}
	got := map[string]string{}
	for _, c := range Merge(base, local, remote) {
		got[c.Path] = c.Action
		if c.Conflict {
			got[c.Path] += "!"
		}
	}
	want := map[string]string{"config/take": "update", "config/gone": "delete", "config/clash": "update!", "config/new": "add"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestApplyUndoAndRecover(t *testing.T) {
	root, undo, stage := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(dir, p, s string) string {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return full
	}
	read := func(p string) string {
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			return "-"
		}
		return string(data)
	}
	write(root, "config/a", "old")
	write(root, "config/del", "bye")
	writes := []Write{{Path: "config/a", From: write(stage, "a", "new")}, {Path: "config/b", From: write(stage, "b", "added")}, {Path: "config/del"}}
	id, err := Apply(root, undo, writes)
	if err != nil {
		t.Fatal(err)
	}
	if read("config/a")+read("config/b")+read("config/del") != "newadded-" {
		t.Fatal("apply")
	}
	if err := Undo(root, undo, id); err != nil {
		t.Fatal(err)
	}
	if read("config/a")+read("config/b")+read("config/del") != "old-bye" {
		t.Fatal("undo", read("config/a"), read("config/b"), read("config/del"))
	}
	// обірване застосування відкочується при наступному старті
	id, _ = Apply(root, undo, writes)
	j, _ := readJournal(filepath.Join(undo, id))
	j.Done = false
	_ = writeJournal(filepath.Join(undo, id), j)
	if err := Recover(root, undo); err != nil {
		t.Fatal(err)
	}
	if read("config/a") != "old" {
		t.Fatal("recover")
	}
	if _, err := Apply(root, undo, []Write{{Path: "../evil", From: writes[0].From}}); err == nil {
		t.Fatal("вихід за теку прийнято")
	}
}

func TestHostileSnapshotRejected(t *testing.T) {
	h := strings.Repeat("a", 64)
	for _, f := range []File{{Path: "../x", Hash: h}, {Path: "C:/x", Hash: h}, {Path: "mods/x.exe", Hash: h},
		{Path: "mods/x.jar", Hash: "zz"}, {Path: "mods/x.jar", Hash: h, Src: &Source{URL: "https://evil.example/x.jar"}}} {
		if (&Snapshot{V: 1, Files: []File{f}}).Validate() == nil {
			t.Errorf("прийнято %+v", f)
		}
	}
}

func TestGCKeepsHeadsAndRepacks(t *testing.T) {
	ctx, mem := context.Background(), newMem()
	r := openRepo(t, mem)
	var last *Snapshot
	for i := range 13 {
		parent := ""
		if last != nil {
			parent = last.ID
		}
		last = push(t, r, "b-1", "pc", parent, map[string]string{"config/same": "s", "config/n": strconv.Itoa(i) + strings.Repeat("-", 100)})
	}
	if err := r.GC(ctx, time.Now().Add(100*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	history, _ := r.History(ctx, "b-1")
	if len(history) != 10 {
		t.Fatalf("знімків %d", len(history))
	}
	fresh := openRepo(t, mem)
	for _, h := range history {
		s, err := fresh.Snapshot(ctx, "b-1", h.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range s.Files {
			if err := fresh.Fetch(ctx, f, filepath.Join(t.TempDir(), "f")); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestGDriveResumesAndRetries(t *testing.T) {
	var mu sync.Mutex
	var got []byte
	total, throttled, breakOnce := 0, 0, true
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == "POST":
			if throttled == 0 {
				throttled++
				w.WriteHeader(429)
				return
			}
			w.Header().Set("Location", srv.URL+"/session")
		case r.Method == "PUT":
			rng := r.Header.Get("Content-Range")
			body, _ := io.ReadAll(r.Body)
			if !strings.HasPrefix(rng, "bytes */") {
				var a, b int
				_, _ = fmt.Sscanf(rng, "bytes %d-%d/%d", &a, &b, &total)
				if a > 0 && breakOnce {
					breakOnce = false
					w.WriteHeader(400) // «вимкнення» на другому шматку
					return
				}
				got = append(got[:a], body...)
			}
			if len(got) == total && total > 0 {
				_ = json.NewEncoder(w).Encode(map[string]string{"id": "x", "size": strconv.Itoa(total)})
				return
			}
			w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(got)-1))
			w.WriteHeader(308)
		}
	}))
	defer srv.Close()
	g := NewGDrive(func(context.Context, bool) (string, error) { return "t", nil }, srv.Client(), filepath.Join(t.TempDir(), "j.json"))
	g.API, g.UploadAPI, g.Backoff = srv.URL, srv.URL, time.Millisecond
	data := bytes.Repeat([]byte("abc"), chunkSize/2)
	if _, err := g.Upload(context.Background(), "p", "n", "", bytes.NewReader(data), int64(len(data))); err == nil {
		t.Fatal("очікувався обрив")
	}
	o, err := g.Upload(context.Background(), "p", "n", "", bytes.NewReader(data), int64(len(data)))
	if err != nil || o.ID != "x" || !bytes.Equal(got, data) {
		t.Fatal(err, o, len(got))
	}
}

// Trim із purge стирає дані прибраних версій і лишає все потрібне рештою.
func TestTrimPurge(t *testing.T) {
	ctx, mem := context.Background(), newMem()
	r := openRepo(t, mem)
	id := NewCloudID()
	for _, data := range []string{"first", "second"} {
		list := items(t, map[string]string{"W/level.dat": data})
		if _, err := r.Push(ctx, PushRequest{CloudID: id, Kind: KindWorld, Name: "W", Device: "d",
			Selection: Selection{Included: []string{"W"}}, Items: list}, func(int64, int64) {}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	// Свіжі об'єкти не чіпаються, тому час їх зміни відсувається в минуле.
	mem.mu.Lock()
	before := 0
	for _, f := range mem.files {
		f.Modified = time.Now().Add(-100 * time.Hour)
		before++
	}
	mem.mu.Unlock()
	removed, err := r.Trim(ctx, id, 1, 0, true)
	if err != nil || len(removed) != 1 {
		t.Fatal(removed, err)
	}
	// Знімок, пакет і його індекс зникають без кошика.
	if got := before - len(mem.files); got != 3 {
		t.Fatalf("видалено %d файлів", got)
	}
	h, err := r.History(ctx, id)
	if err != nil || len(h) != 1 {
		t.Fatal(h, err)
	}
	s, err := r.Snapshot(ctx, id, h[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Fetch(ctx, s.Files[0], filepath.Join(t.TempDir(), "level.dat")); err != nil {
		t.Fatal(err)
	}
}
