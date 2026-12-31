package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/modsource"
	"shaurma-launcher-backend/internal/modtrust"
	"shaurma-launcher-backend/internal/safedel"
)

const (
	trustMaxArchiveJars  = 2000
	trustMaxArchiveBytes = 4 << 30
)

func (a *App) modTrust() *modtrust.Store {
	a.servicesMu.Lock()
	defer a.servicesMu.Unlock()
	if a.trust == nil {
		st, fresh := modtrust.Open(filepath.Join(a.cfg.Dir(), "trusted-mods.json"))
		a.trust = st
		if fresh && a.customPacks != nil {
			// Джерела, прикріплені до появи перевірки, гравець теж вибирав сам.
			for _, p := range a.customPacks.List() {
				if c, err := a.packSourceStore(p.ID).Load(); err == nil {
					for _, s := range c.Sources {
						_ = st.AddSource(s.Path)
					}
				}
			}
		}
	}
	return a.trust
}

func (a *App) lookupModrinth(files []modtrust.File) (map[string]bool, error) {
	hashes := make([]string, 0, len(files))
	for _, f := range files {
		hashes = append(hashes, f.SHA1)
	}
	m, err := a.modrinth.GetVersionsByHashes(hashes)
	out := map[string]bool{}
	for h := range m {
		out[strings.ToLower(h)] = true
	}
	return out, err
}

func (a *App) lookupCurseForge(files []modtrust.File) (map[string]bool, error) {
	out := map[string]bool{}
	if !custompack.CurseForgeAvailable() {
		return out, nil
	}
	byPrint := map[string][]string{}
	var prints []string
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		fp, err := export.Murmur2Fingerprint(f.Path)
		if err != nil {
			continue
		}
		if byPrint[fp] == nil {
			prints = append(prints, fp)
		}
		byPrint[fp] = append(byPrint[fp], f.SHA1)
	}
	client := custompack.NewCurseForgeClient()
	for i := 0; i < len(prints); i += 100 {
		ms, err := client.ResolveFingerprints(prints[i:min(i+100, len(prints))])
		if err != nil {
			return out, err
		}
		for fp := range ms {
			for _, h := range byPrint[fp] {
				out[h] = true
			}
		}
	}
	return out, nil
}

func (a *App) checkTrust(files []modtrust.File) modtrust.Result {
	return a.modTrust().Check(files, a.lookupModrinth, a.lookupCurseForge)
}

func trustFile(p string) (modtrust.File, bool) {
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return modtrust.File{}, false
	}
	h, err := fsutil.SHA1File(p)
	if err != nil {
		return modtrust.File{}, false
	}
	return modtrust.File{Name: filepath.Base(p), Path: p, SHA1: h, Size: fi.Size()}, true
}

// CheckModFiles — які з jar-файлів, що їх додає гравець, невідомі.
func (a *App) CheckModFiles(paths []string) modtrust.Result {
	var files []modtrust.File
	for _, p := range paths {
		if strings.EqualFold(filepath.Ext(p), ".jar") {
			if f, ok := trustFile(p); ok {
				files = append(files, f)
			}
		}
	}
	return a.checkTrust(files)
}

// CheckModpackFiles — невідомі jar у файлі збірки: вкладені в архів і ті, що качаються не з Modrinth.
func (a *App) CheckModpackFiles(archivePath string) (modtrust.Result, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return modtrust.Result{}, fmt.Errorf("не вдалося відкрити архів: %w", err)
	}
	defer zr.Close()
	tmp, err := os.MkdirTemp("", "shaurma-trust-*")
	if err != nil {
		return modtrust.Result{}, err
	}
	defer safedel.RemoveAll(tmp)

	var files []modtrust.File
	left := int64(trustMaxArchiveBytes)
	for _, f := range zr.File {
		if path.Base(f.Name) == "modrinth.index.json" && f.UncompressedSize64 < 64<<20 {
			files = append(files, mrpackTrustFiles(f)...)
			continue
		}
		if f.FileInfo().IsDir() || !strings.EqualFold(path.Ext(f.Name), ".jar") {
			continue
		}
		if len(files) >= trustMaxArchiveJars || left <= 0 {
			break
		}
		dst := filepath.Join(tmp, fmt.Sprintf("%d.jar", len(files)))
		n, err := unzipTo(f, dst, left)
		if err != nil {
			return modtrust.Result{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		left -= n
		if tf, ok := trustFile(dst); ok {
			tf.Name = path.Base(f.Name)
			files = append(files, tf)
		}
	}
	return a.checkTrust(files), nil
}

func unzipTo(f *zip.File, dst string, limit int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	n, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if err == nil && n > limit {
		err = fmt.Errorf("архів завеликий")
	}
	return n, err
}

func mrpackTrustFiles(f *zip.File) []modtrust.File {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	var idx struct {
		Files []struct {
			Path     string            `json:"path"`
			Hashes   map[string]string `json:"hashes"`
			FileSize int64             `json:"fileSize"`
		} `json:"files"`
	}
	if json.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(&idx) != nil {
		return nil
	}
	var out []modtrust.File
	for _, x := range idx.Files {
		if strings.EqualFold(path.Ext(x.Path), ".jar") {
			out = append(out, modtrust.File{Name: path.Base(x.Path), SHA1: x.Hashes["sha1"], Size: x.FileSize})
		}
	}
	return out
}

// unknownPackMods — увімкнені невідомі моди збірки. Моди з джерел, які прикріпив гравець, відомі.
func (a *App) unknownPackMods(packID string) modtrust.Result {
	modsDir := a.instanceModsDir(packID)
	entries, _ := os.ReadDir(modsDir)
	trust := a.modTrust()
	src, _ := a.packSourceStore(packID).Load()
	var files []modtrust.File
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".jar") {
			continue
		}
		f, ok := trustFile(filepath.Join(modsDir, e.Name()))
		if ok && !fromTrustedSource(trust, src, f) {
			files = append(files, f)
		}
	}
	return a.checkTrust(files)
}

func fromTrustedSource(trust *modtrust.Store, cfg modsource.Config, f modtrust.File) bool {
	var orig string
	if s := cfg.FileSource(f.Name); s != nil && trust.HasSource(s.Path) {
		orig = s.Original(f.Name)
	} else if s := cfg.FolderSource(); s != nil && trust.HasSource(s.Path) {
		orig = filepath.Join(s.Path, f.Name)
	} else {
		return false
	}
	h, err := fsutil.SHA1File(orig)
	return err == nil && strings.EqualFold(h, f.SHA1)
}

// TrustMods запам'ятовує рішення гравця довіряти файлам.
func (a *App) TrustMods(files []modtrust.File) error { return a.modTrust().Trust(files) }

// UntrustMod скасовує довіру до файлу.
func (a *App) UntrustMod(sha1 string) error { return a.modTrust().Untrust(sha1) }

// GetModTrust — теки проєктів і файли, яким довіряє гравець.
func (a *App) GetModTrust() modtrust.View { return a.modTrust().View() }

// AddTrustedFolder відкриває вибір теки проєктів і додає її.
func (a *App) AddTrustedFolder() (modtrust.View, error) {
	if dir := bridgeDialogOpenFile("Тека з вашими проєктами модів", true, nil); dir != "" {
		if err := a.modTrust().AddFolder(dir); err != nil {
			return modtrust.View{}, err
		}
	}
	return a.modTrust().View(), nil
}

// RemoveTrustedFolder прибирає теку проєктів.
func (a *App) RemoveTrustedFolder(dir string) (modtrust.View, error) {
	err := a.modTrust().RemoveFolder(dir)
	return a.modTrust().View(), err
}

// warnUnknownAfterShare попереджає про невідомі моди у збірці, отриманій від іншого гравця.
func (a *App) warnUnknownAfterShare(packID, from string) {
	if !a.cfg.GetSettings().WarnUnknownFiles {
		return
	}
	res := a.unknownPackMods(packID)
	if len(res.Unknown) == 0 {
		return
	}
	log.Printf("mod-trust: %s від %s: невідомих модів %d", packID, from, len(res.Unknown))
	a.emit("mods:unknown", map[string]any{"packId": packID, "from": from, "unknown": res.Unknown, "complete": res.Complete})
}
