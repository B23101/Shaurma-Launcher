package custompack

// Імпорт збірок packwiz (pack.toml за посиланням): збірка перетворюється на звичайний .mrpack,
// який далі ставить наявний імпорт (завантаження з перевіркою хешів, прогрес, пауза).

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

// Межі, щоб зламана або зловмисна збірка не заповнила диск.
const (
	packwizMaxTOML      = 4 << 20   // один .toml
	packwizMaxFiles     = 20000     // записів в index.toml
	packwizMaxOverrides = 2 << 30   // сумарно файлів, що кладуться в overrides/
	packwizMaxOneFile   = 512 << 20 // один такий файл
)

// PackwizProgress — прогрес підготовки збірки packwiz.
type PackwizProgress struct {
	Done  int    `json:"done"`
	Total int    `json:"total"`
	File  string `json:"file"`
}

// tomlDoc — результат мінімального розбору TOML: таблиці «a.b» → ключ → значення (рядок, int64 або bool).
// Масиви таблиць [[x]] — у arrays["x"]. Цього вистачає для файлів packwiz.
type tomlDoc struct {
	tables map[string]map[string]any
	arrays map[string][]map[string]any
}

func (d *tomlDoc) str(table, key string) string {
	if t := d.tables[table]; t != nil {
		if s, ok := t[key].(string); ok {
			return s
		}
	}
	return ""
}

func (d *tomlDoc) num(table, key string) int64 {
	if t := d.tables[table]; t != nil {
		if n, ok := t[key].(int64); ok {
			return n
		}
	}
	return 0
}

// parseTOML розбирає підмножину TOML, яку використовує packwiz: таблиці, масиви таблиць,
// key = "рядок" | 'рядок' | число | true/false. Рядки інших видів пропускаються.
func parseTOML(data string) (*tomlDoc, error) {
	doc := &tomlDoc{tables: map[string]map[string]any{"": {}}, arrays: map[string][]map[string]any{}}
	cur := doc.tables[""]
	sc := bufio.NewScanner(strings.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), packwizMaxTOML)
	for line := 1; sc.Scan(); line++ {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if strings.HasPrefix(l, "[[") {
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(stripTOMLComment(l), "[["), "]]"))
			m := map[string]any{}
			doc.arrays[name] = append(doc.arrays[name], m)
			cur = m
			continue
		}
		if strings.HasPrefix(l, "[") {
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(stripTOMLComment(l), "["), "]"))
			name = strings.ReplaceAll(name, `"`, "")
			if doc.tables[name] == nil {
				doc.tables[name] = map[string]any{}
			}
			cur = doc.tables[name]
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			return nil, fmt.Errorf("рядок %d: очікувалось ключ = значення", line)
		}
		key := strings.Trim(strings.TrimSpace(k), `"'`)
		val, ok := parseTOMLValue(strings.TrimSpace(v))
		if ok {
			cur[key] = val
		}
	}
	return doc, sc.Err()
}

func stripTOMLComment(s string) string {
	if i := strings.Index(s, "#"); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func parseTOMLValue(v string) (any, bool) {
	switch {
	case strings.HasPrefix(v, `"`):
		var b strings.Builder
		for i := 1; i < len(v); i++ {
			c := v[i]
			if c == '"' {
				return b.String(), true
			}
			if c == '\\' && i+1 < len(v) {
				i++
				switch v[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case 'r':
					b.WriteByte('\r')
				case 'u':
					if i+4 < len(v) {
						if r, err := strconv.ParseUint(v[i+1:i+5], 16, 32); err == nil {
							b.WriteRune(rune(r))
							i += 4
							continue
						}
					}
					b.WriteByte('u')
				default:
					b.WriteByte(v[i])
				}
				continue
			}
			b.WriteByte(c)
		}
		return nil, false
	case strings.HasPrefix(v, "'"):
		if end := strings.Index(v[1:], "'"); end >= 0 {
			return v[1 : 1+end], true
		}
		return nil, false
	case strings.HasPrefix(v, "true"):
		return true, true
	case strings.HasPrefix(v, "false"):
		return false, true
	default:
		num := stripTOMLComment(v)
		if n, err := strconv.ParseInt(strings.ReplaceAll(num, "_", ""), 10, 64); err == nil {
			return n, true
		}
		return nil, false
	}
}

// packwizRelPath перевіряє шлях файлу збірки: лише відносний, без виходу за межі теки гри.
func packwizRelPath(p string) (string, error) {
	p = strings.ReplaceAll(p, `\`, "/")
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return "", fmt.Errorf("недопустимий шлях у збірці: %q", p)
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("недопустимий шлях у збірці: %q", p)
	}
	return clean, nil
}

func newPackwizHash(format string) hash.Hash {
	switch strings.ToLower(format) {
	case "sha1":
		return sha1.New()
	case "sha256":
		return sha256.New()
	case "sha512":
		return sha512.New()
	case "md5":
		return md5.New()
	}
	return nil // murmur2 (відбиток CurseForge) — не перевіряємо
}

type packwizFetcher struct {
	ctx    context.Context
	client *http.Client
}

func (f *packwizFetcher) get(u string, limit int64) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher (packwiz import)")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", u, resp.StatusCode)
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: файл завеликий", u)
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, limit+1), resp.Body}, nil
}

func (f *packwizFetcher) toml(u string) (*tomlDoc, error) {
	return f.tomlChecked(u, "", "")
}

// tomlChecked завантажує .toml і, якщо відомий хеш, звіряє його до розбору.
func (f *packwizFetcher) tomlChecked(u, hashFormat, want string) (*tomlDoc, error) {
	rc, err := f.get(u, packwizMaxTOML)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	if len(data) > packwizMaxTOML {
		return nil, fmt.Errorf("%s: файл завеликий", u)
	}
	if h := newPackwizHash(hashFormat); h != nil && want != "" {
		h.Write(data)
		if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
			return nil, fmt.Errorf("%s: хеш не збігається", u)
		}
	}
	doc, err := parseTOML(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", u, err)
	}
	return doc, nil
}

func resolveRef(base *url.URL, rel string) (string, error) {
	r, err := url.Parse(strings.ReplaceAll(rel, `\`, "/"))
	if err != nil {
		return "", err
	}
	return base.ResolveReference(r).String(), nil
}

// packwizDependencies переводить [versions] з pack.toml у dependencies .mrpack.
func packwizDependencies(doc *tomlDoc) (map[string]string, error) {
	deps := map[string]string{}
	mc := doc.str("versions", "minecraft")
	if mc == "" {
		return nil, errors.New("у pack.toml немає версії Minecraft ([versions] minecraft)")
	}
	deps["minecraft"] = mc
	for pw, mr := range map[string]string{"forge": "forge", "neoforge": "neoforge", "fabric": "fabric-loader", "quilt": "quilt-loader"} {
		if v := doc.str("versions", pw); v != "" {
			deps[mr] = v
		}
	}
	return deps, nil
}

// ConvertPackwizToMrpack завантажує збірку packwiz за посиланням на pack.toml і пише еквівалентний .mrpack у outPath.
// Моди з Modrinth і CurseForge потрапляють у files[] (їх завантажить імпорт), решта файлів — в overrides/.
func ConvertPackwizToMrpack(ctx context.Context, packURL, outPath string, cf *CurseForgeClient, onProgress func(PackwizProgress)) (err error) {
	u, err := url.Parse(strings.TrimSpace(packURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("вкажіть посилання http(s) на pack.toml")
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".toml") {
		u.Path = strings.TrimSuffix(u.Path, "/") + "/pack.toml"
	}
	f := &packwizFetcher{ctx: ctx, client: &http.Client{Timeout: 10 * time.Minute}}
	report := func(p PackwizProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	pack, err := f.toml(u.String())
	if err != nil {
		return fmt.Errorf("pack.toml: %w", err)
	}
	deps, err := packwizDependencies(pack)
	if err != nil {
		return err
	}
	indexRel := pack.str("index", "file")
	if indexRel == "" {
		return errors.New("у pack.toml немає [index] file")
	}
	indexURL, err := resolveRef(u, indexRel)
	if err != nil {
		return err
	}
	idx, err := f.tomlChecked(indexURL, pack.str("index", "hash-format"), pack.str("index", "hash"))
	if err != nil {
		return fmt.Errorf("index.toml: %w", err)
	}
	indexBase, _ := url.Parse(indexURL)
	entries := idx.arrays["files"]
	if len(entries) > packwizMaxFiles {
		return fmt.Errorf("забагато файлів у збірці (%d)", len(entries))
	}
	idxHashFormat := idx.str("", "hash-format")

	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer func() {
		out.Close()
		if err != nil {
			os.Remove(outPath)
		}
	}()
	zw := zip.NewWriter(out)
	index := mrpackIndex{
		FormatVersion: 1, Game: "minecraft",
		VersionID:    firstNonEmptyStr([]string{pack.str("", "version"), "1.0"}),
		Name:         firstNonEmptyStr([]string{pack.str("", "name"), "packwiz"}),
		Summary:      pack.str("", "description"),
		Dependencies: deps,
		Files:        []mrpackFile{},
	}
	var overrideBytes int64
	var skipped []string
	var pending []packwizRemote

	for i, e := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, _ := e["file"].(string)
		report(PackwizProgress{Done: i, Total: len(entries), File: rel})
		relPath, err := packwizRelPath(rel)
		if err != nil {
			return err
		}
		fileURL, err := resolveRef(indexBase, rel)
		if err != nil {
			return err
		}
		isMeta, _ := e["metafile"].(bool)
		if !isMeta {
			hf, _ := e["hash-format"].(string)
			hv, _ := e["hash"].(string)
			n, err := packwizCopyOverride(f, zw, fileURL, "overrides/"+relPath, firstNonEmptyStr([]string{hf, idxHashFormat}), hv)
			if err != nil {
				return fmt.Errorf("%s: %w", relPath, err)
			}
			if overrideBytes += n; overrideBytes > packwizMaxOverrides {
				return errors.New("файли збірки завеликі")
			}
			continue
		}
		hf, _ := e["hash-format"].(string)
		hv, _ := e["hash"].(string)
		meta, err := f.tomlChecked(fileURL, firstNonEmptyStr([]string{hf, idxHashFormat}), hv)
		if err != nil {
			return fmt.Errorf("%s: %w", relPath, err)
		}
		if strings.EqualFold(meta.str("", "side"), "server") {
			continue
		}
		name := meta.str("", "filename")
		target, err := packwizRelPath(path.Join(path.Dir(relPath), name))
		if err != nil || name == "" {
			return fmt.Errorf("%s: немає імені файлу", relPath)
		}
		dl := meta.str("download", "url")
		if strings.EqualFold(meta.str("download", "mode"), "metadata:curseforge") || dl == "" {
			pid, fid := meta.num("update.curseforge", "project-id"), meta.num("update.curseforge", "file-id")
			if pid > 0 && fid > 0 && cf != nil {
				dl = cf.ResolveFileDownloadURL(int(pid), int(fid), name)
			}
		}
		if dl == "" {
			skipped = append(skipped, target)
			continue
		}
		pending = append(pending, packwizRemote{
			path: target, url: dl,
			hashFormat: strings.ToLower(meta.str("download", "hash-format")),
			hash:       strings.ToLower(meta.str("download", "hash")),
		})
	}

	// Моди з Modrinth — у files[] з офіційними хешами й розміром (їх завантажить і перевірить імпорт).
	official := packwizModrinthLookup(f, pending)
	for _, r := range pending {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		report(PackwizProgress{Done: len(entries), Total: len(entries), File: r.path})
		if mf, ok := official[r.hash]; ok {
			mf.Path = r.path
			index.Files = append(index.Files, mf)
			continue
		}
		// Решта (CurseForge, інші сайти): завантажуємо самі з перевіркою хешу й кладемо в overrides/.
		n, err := packwizCopyOverride(f, zw, r.url, "overrides/"+r.path, r.hashFormat, r.hash)
		if err != nil {
			return fmt.Errorf("%s: %w", r.path, err)
		}
		if overrideBytes += n; overrideBytes > packwizMaxOverrides {
			return errors.New("файли збірки завеликі")
		}
	}
	report(PackwizProgress{Done: len(entries), Total: len(entries)})
	if len(skipped) > 0 {
		index.Summary = strings.TrimSpace(index.Summary + "\nНе вдалося отримати: " + strings.Join(skipped, ", "))
	}
	w, err := zw.Create("modrinth.index.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(index); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return out.Close()
}

// packwizCopyOverride завантажує звичайний файл збірки, перевіряє хеш і кладе його в архів.
func packwizCopyOverride(f *packwizFetcher, zw *zip.Writer, fileURL, zipPath, hashFormat, want string) (int64, error) {
	rc, err := f.get(fileURL, packwizMaxOneFile)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	w, err := zw.Create(zipPath)
	if err != nil {
		return 0, err
	}
	h := newPackwizHash(hashFormat)
	var dst io.Writer = w
	if h != nil {
		dst = io.MultiWriter(w, h)
	}
	n, err := io.Copy(dst, rc)
	if err != nil {
		return n, err
	}
	if n > packwizMaxOneFile {
		return n, errors.New("файл завеликий")
	}
	if h != nil && want != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		return n, errors.New("хеш не збігається")
	}
	return n, nil
}

// packwizRemote — мод збірки, що завантажується за посиланням.
type packwizRemote struct {
	path, url, hashFormat, hash string
}

// packwizModrinthLookup шукає моди з cdn.modrinth.com через API Modrinth (пакетно, за SHA1/SHA512)
// і повертає їхні записи files[] з обома хешами, розміром і посиланням. Ключ — хеш з packwiz.
func packwizModrinthLookup(f *packwizFetcher, pending []packwizRemote) map[string]mrpackFile {
	out := map[string]mrpackFile{}
	byAlgo := map[string][]string{}
	for _, r := range pending {
		u, err := url.Parse(r.url)
		if err != nil || !strings.EqualFold(u.Hostname(), "cdn.modrinth.com") || r.hash == "" {
			continue
		}
		if r.hashFormat == "sha1" || r.hashFormat == "sha512" {
			byAlgo[r.hashFormat] = append(byAlgo[r.hashFormat], r.hash)
		}
	}
	for algo, hashes := range byAlgo {
		for start := 0; start < len(hashes); start += 500 {
			end := min(start+500, len(hashes))
			body, _ := json.Marshal(map[string]any{"hashes": hashes[start:end], "algorithm": algo})
			req, err := http.NewRequestWithContext(f.ctx, http.MethodPost, modrinthAPIBase+"/version_files", strings.NewReader(string(body)))
			if err != nil {
				continue
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("User-Agent", "ShaurmaLauncher (packwiz import)")
			resp, err := f.client.Do(req)
			if err != nil {
				continue
			}
			var res map[string]struct {
				Files []struct {
					Hashes map[string]string `json:"hashes"`
					URL    string            `json:"url"`
					Size   int64             `json:"size"`
				} `json:"files"`
			}
			if resp.StatusCode == http.StatusOK {
				_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&res)
			}
			resp.Body.Close()
			for h, v := range res {
				for _, file := range v.Files {
					if !strings.EqualFold(file.Hashes[algo], h) || file.Hashes["sha1"] == "" || file.Hashes["sha512"] == "" {
						continue
					}
					out[strings.ToLower(h)] = mrpackFile{
						Hashes:    map[string]string{"sha1": file.Hashes["sha1"], "sha512": file.Hashes["sha512"]},
						Downloads: []string{file.URL},
						FileSize:  file.Size,
						Env:       map[string]string{"client": "required", "server": "required"},
					}
				}
			}
		}
	}
	return out
}

// modrinthAPIBase — змінна для тестів.
var modrinthAPIBase = "https://api.modrinth.com/v2"
