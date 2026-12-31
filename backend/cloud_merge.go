package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/multibuild"
	"shaurma-launcher-backend/internal/safedel"
)

// Отримання з хмари: перегляд змін, злиття гілок і повернення до давнішої версії.
//
// Кожна збірка на кожному ПК відправляє у власну гілку. Чужа версія, яка продовжує нашу, просто береться. Якщо
// гілки розійшлися, зміни рахуються від їхньої спільної версії: так правки одного ПК не вважаються скасуванням
// правок іншого.

// includes — чи враховано вже версію в цій збірці.
func (l *cloudLink) includes(snapshot string) bool {
	return snapshot == l.Base || slices.Contains(l.Merged, snapshot) || slices.Contains(l.Line, snapshot)
}

// moveBase — позначає, що збірка стоїть на версії snap.
func (l *cloudLink) moveBase(snap *cloud.Snapshot) {
	if l.Base != snap.ID {
		l.Line = snap.Line
		l.Merged = slices.DeleteFunc(l.Merged, func(id string) bool { return slices.Contains(snap.Line, id) })
	}
	l.Base = snap.ID
	l.dropStaleUpdate()
}

func (l *cloudLink) dropStaleUpdate() {
	if l.Update != nil && (l.Update.Snapshot == "" || l.includes(l.Update.Snapshot)) {
		l.Update = nil
	}
}

// cloudBranch — гілка збірки. Своя в кожної збірки кожного лаунчера, навіть коли їх кілька на одному ПК.
func (a *App) cloudBranch(kind, id string, link *cloudLink) string {
	if link.Branch != "" {
		return link.Branch
	}
	device, _ := a.cloudDevice()
	return cloud.HashBytes([]byte(strings.Join([]string{device, a.cfg.Dir(), kind, id}, "\x00")))[:16]
}

// cloudLine — версії, з яких виросла збірка.
func (a *App) cloudLine(ctx context.Context, repo *cloud.Repo, link *cloudLink) []string {
	if len(link.Line) == 0 && link.Base != "" {
		if base, err := repo.Snapshot(ctx, link.CloudID, link.Base); err == nil {
			link.Line = repo.Lineage(ctx, link.CloudID, base)
		}
	}
	return append(slices.Clone(link.Line), link.Merged...)
}

// nameMods записує ID модів у файли, які відправляються: за ними інший ПК упізнає нову версію того самого мода.
func nameMods(items []cloud.Item) {
	for i := range items {
		if it := &items[i]; it.Abs != "" && cloud.IsMod(it.Path) {
			it.Mod = mods.JarID(it.Abs)
		}
	}
}

// CloudReviewView — що зміниться на цьому ПК.
type CloudReviewView struct {
	Snapshot   string    `json:"snapshot"`
	DeviceName string    `json:"deviceName"`
	Build      string    `json:"build,omitempty"`
	At         time.Time `json:"at"`
	Restore    bool      `json:"restore"`
	// Merge — гілки розійшлися: після злиття збірку треба відправити, щоб результат побачили інші ПК.
	Merge   bool           `json:"merge,omitempty"`
	Changes []cloud.Change `json:"changes"`
}

type cloudPlan struct {
	link    *cloudLink
	repo    *cloud.Repo
	snap    *cloud.Snapshot
	restore bool
	rel     cloud.Relation
	base    map[string]string // шлях -> хеш у спільній версії
	sizes   map[string]int64
	changes []cloud.Change
}

// unknownHash позначає файл, стан якого у спільній версії невідомий: будь-яка відмінність стає питанням до гравця.
const unknownHash = "?"

// planReview рахує зміни. snapshot "" — найновіша версія; restore — повернення саме до того стану, без злиття.
func (a *App) planReview(ctx context.Context, kind, id, snapshot string, restore bool) (*cloudPlan, error) {
	link, err := a.loadLink(kind, id)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, errors.New("у цієї збірки ще немає хмарної копії")
	}
	repo, _, err := a.cloudRepo(ctx, link.Account)
	if err != nil {
		return nil, err
	}
	snap, err := cloudSnapshot(ctx, repo, link.CloudID, snapshot)
	if err != nil {
		return nil, err
	}
	p := &cloudPlan{link: link, repo: repo, snap: snap, restore: restore, base: map[string]string{}, sizes: map[string]int64{}}
	ancestor := ""
	p.rel, ancestor = cloud.Relate(link.Base, a.cloudLine(ctx, repo, link), snap.ID, repo.Lineage(ctx, link.CloudID, snap))
	if p.rel == cloud.RelBehind && !restore {
		return p, nil
	}

	// Локальний стан рахується по обох наборах: і вибраному тут, і в копії.
	probe := *link
	probe.Selection = snap.Selection
	if restore && len(link.Selection.Included) > 0 {
		probe.Selection = link.Selection
	}
	probe.Selection = cloud.Selection{Included: append(slices.Clone(probe.Selection.Included), snap.Selection.Included...),
		Excluded: snap.Selection.Excluded}
	probe.Look, probe.Settings = true, true
	items, err := a.collectItems(ctx, kind, id, &probe)
	if err != nil {
		return nil, err
	}
	local := map[string]string{}
	for _, it := range items {
		local[it.Path] = it.Hash
	}

	var common []cloud.File
	switch {
	case restore:
		p.base = local
	case p.rel != cloud.RelDiverged:
		for path, k := range link.Files {
			p.base[path], p.sizes[path] = k.Hash, k.Size
		}
		if base, err := repo.Snapshot(ctx, link.CloudID, link.Base); link.Base != "" && err == nil {
			common = base.Files
		}
	default:
		base, err := repo.Snapshot(ctx, link.CloudID, ancestor)
		if ancestor == "" || errors.Is(err, cloud.ErrNotFound) {
			for _, f := range snap.Files {
				if _, had := link.Files[f.Path]; had || local[f.Path] != "" {
					p.base[f.Path] = unknownHash
				}
			}
			break
		}
		if err != nil {
			return nil, err
		}
		common = base.Files
		for _, f := range common {
			p.base[f.Path], p.sizes[f.Path] = f.Hash, f.Size
		}
	}
	p.changes = cloud.Merge(p.base, local, snap)
	if slices.ContainsFunc(p.changes, func(c cloud.Change) bool { return c.Action == cloud.ActionAdd && cloud.IsMod(c.Path) }) {
		p.changes = cloud.MarkMods(p.changes, localMods(items, snap.Files, common), common)
	}
	for i := range p.changes {
		c := &p.changes[i]
		if restore {
			c.Conflict, c.Removed = false, false
		}
		c.Mergeable = c.Conflict && c.Action == cloud.ActionUpdate && multibuild.Params(c.Path) &&
			p.base[c.Path] != unknownHash && repo.Has(ctx, p.base[c.Path])
	}
	return p, nil
}

// localMods — моди цього ПК з усім, за чим їх можна впізнати.
func localMods(items []cloud.Item, lists ...[]cloud.File) []cloud.File {
	known := map[string]cloud.File{}
	for _, list := range lists {
		for _, f := range list {
			if f.Mod != "" || f.Src != nil {
				known[f.Hash] = f
			}
		}
	}
	var out []cloud.File
	for _, it := range items {
		if !cloud.IsMod(it.Path) || it.Abs == "" {
			continue
		}
		f := cloud.File{Path: it.Path, Hash: it.Hash, Src: known[it.Hash].Src, Mod: known[it.Hash].Mod}
		if f.Mod == "" {
			f.Mod = mods.JarID(it.Abs)
		}
		out = append(out, f)
	}
	return out
}

// CloudReview — перелік змін перед застосуванням. snapshot "" — найновіша версія.
func (a *App) CloudReview(kind, id, snapshot string, restore bool) (CloudReviewView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	p, err := a.planReview(ctx, kind, id, snapshot, restore)
	if err != nil {
		return CloudReviewView{}, cloudErr(err)
	}
	if len(p.changes) == 0 && !restore && !p.link.includes(p.snap.ID) {
		if p.rel == cloud.RelDiverged {
			p.markMerged(a.cloudLine(ctx, p.repo, p.link))
		} else {
			acceptSnapshot(p.link, p.snap)
		}
		if err := a.saveLink(kind, id, p.link); err != nil {
			return CloudReviewView{}, err
		}
		a.emit("cloud:changed", nil)
	}
	return CloudReviewView{Snapshot: p.snap.ID, DeviceName: p.snap.DeviceName, Build: p.snap.Build, At: p.snap.At, Restore: restore,
		Merge: !restore && p.rel == cloud.RelDiverged, Changes: append([]cloud.Change{}, p.changes...)}, nil
}

// markMerged запам'ятовує злиту гілку: наступне відправлення об'єднає обидві.
func (p *cloudPlan) markMerged(line []string) {
	l := p.link
	l.Merged = append(l.Merged, p.snap.ID)
	l.Line = append(line, p.snap.Line...)
	slices.Sort(l.Line)
	l.Line = slices.DeleteFunc(slices.Compact(l.Line), func(id string) bool { return id == l.Base || slices.Contains(l.Merged, id) })
	l.Selection = joinSelections(l.Selection, p.snap.Selection)
	l.dropStaleUpdate()
}

// joinSelections — вибір, у який входить усе, що було в будь-якому з двох.
func joinSelections(a, b cloud.Selection) cloud.Selection {
	out := cloud.Selection{Included: slices.Clone(a.Included)}
	for _, p := range b.Included {
		if !slices.Contains(out.Included, p) {
			out.Included = append(out.Included, p)
		}
	}
	for _, x := range [][2]cloud.Selection{{a, b}, {b, a}} {
		for _, p := range x[0].Excluded {
			if !x[1].Has(p) && !slices.Contains(out.Excluded, p) {
				out.Excluded = append(out.Excluded, p)
			}
		}
	}
	return out
}

// CloudApplyResult — для «Скасувати». Merge — результат злиття ще треба відправити.
type CloudApplyResult struct {
	UndoID string `json:"undoId,omitempty"`
	Files  int    `json:"files"`
	Merge  bool   `json:"merge,omitempty"`
}

const undoLinkFile = "link.json"

// linkUndo — прив'язка до й після отримання: «Скасувати» повертає і її, тому скасоване не вважається новою зміною.
type linkUndo struct {
	Before *cloudLink  `json:"before"`
	Base   string      `json:"base"`
	Merged int         `json:"merged"`
	Update cloudUpdate `json:"update"`
}

func (a *App) undoLink(kind, id string, u linkUndo) error {
	if u.Before == nil {
		return nil
	}
	now, err := a.loadLink(kind, id)
	if err != nil || now == nil || now.Base != u.Base || len(now.Merged) != u.Merged {
		return err // після отримання збірку вже відправляли: її місце в хмарі змінилося
	}
	u.Before.Update = &u.Update
	return a.saveLink(kind, id, u.Before)
}

// cloudLostFiles повідомляє про моди, які автор прибрав із каталогу: у хмарі були лише посилання на них.
func (a *App) cloudLostFiles(name string, lost []cloud.File) {
	if len(lost) == 0 {
		return
	}
	var files []string
	for _, f := range lost {
		files = append(files, filepath.Base(f.Path))
	}
	a.emit("cloud:files-lost", map[string]any{"name": name, "files": files})
}

// CloudApply застосовує вибрані зміни; merge — файли з параметрами, у яких лишаються й власні правки. Нічого не
// міняється, доки все не скачано й не перевірено. Невибране лишається таким, як на цьому ПК.
func (a *App) CloudApply(kind, id, snapshot string, restore bool, paths, merge []string) (res CloudApplyResult, err error) {
	ctx, done, err := startJob(kind + "/" + id)
	if err != nil {
		return res, err
	}
	defer done()
	if a.cloudTargetRunning(kind, id) {
		return res, errors.New("зупиніть гру чи сервер перед оновленням")
	}
	finish := a.beginCloudTask(kind, id, actCloudDown, a.cloudTargetName(kind, id))
	defer func() { finish(err, false) }()
	p, err := a.planReview(ctx, kind, id, snapshot, restore)
	if err != nil {
		return res, cloudErr(err)
	}
	if p.rel == cloud.RelBehind && !restore {
		return res, nil
	}
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return res, err
	}
	var chosen []cloud.Change
	for _, c := range p.changes {
		if slices.Contains(paths, c.Path) || (c.Mergeable && slices.Contains(merge, c.Path)) {
			chosen = append(chosen, c)
		}
	}
	undoRoot, _ := a.undoDir(kind, id)
	stage := filepath.Join(root, ".shaurma", "cloud-stage")
	writes, meta, lost, err := a.stageChanges(ctx, kind, id, p, root, stage, chosen, merge)
	if err != nil {
		return res, cloudErr(err)
	}
	if err := a.backupTouchedWorlds(kind, id, chosen); err != nil {
		return res, err
	}
	// Попередній вигляд і налаштування — щоб «Скасувати» повернуло й їх.
	before, err := a.metaItems(kind, id, &cloudLink{Look: true, Settings: true})
	if err != nil {
		return res, err
	}
	old := *p.link
	old.Merged, old.Line = slices.Clone(old.Merged), slices.Clone(old.Line)
	if len(writes) > 0 || len(meta) > 0 {
		if res.UndoID, err = cloud.Apply(root, undoRoot, writes); err != nil {
			return res, err
		}
		for _, it := range before {
			if err := os.WriteFile(filepath.Join(undoRoot, res.UndoID, it.Path), it.Data, 0o644); err != nil {
				return res, err
			}
		}
		if err := a.applyMeta(kind, id, meta); err != nil {
			return res, err
		}
	}
	_ = safedel.RemoveAll(stage)
	res.Files = len(chosen) - len(lost)
	a.cloudLostFiles(a.cloudTargetName(kind, id), lost)

	// Повернення старої версії не зрушує базу: відмінності лишаються «не відправленими».
	if !restore {
		if err := a.acceptPlan(ctx, kind, id, p, len(chosen) == len(p.changes) && len(merge)+len(lost) == 0); err != nil {
			return res, err
		}
		res.Merge = p.rel == cloud.RelDiverged
		if res.UndoID != "" {
			data, err := json.Marshal(linkUndo{&old, p.link.Base, len(p.link.Merged),
				cloudUpdate{Snapshot: p.snap.ID, DeviceName: p.snap.DeviceName, At: p.snap.At}})
			if err != nil {
				return res, err
			}
			if err := os.WriteFile(filepath.Join(undoRoot, res.UndoID, undoLinkFile), data, 0o644); err != nil {
				return res, err
			}
		}
	}
	a.emit("cloud:changed", nil)
	a.emit("builds:changed", id)
	return res, nil
}

// acceptPlan переносить збірку на отриману версію. whole — взято всі зміни без винятку.
func (a *App) acceptPlan(ctx context.Context, kind, id string, p *cloudPlan, whole bool) error {
	link, snap := p.link, p.snap
	if p.rel == cloud.RelDiverged {
		p.markMerged(a.cloudLine(ctx, p.repo, link))
		link.SyncedAt = time.Now()
		return a.saveLink(kind, id, link)
	}
	// Файли рахуються від хмарної версії: усе, що гравець лишив по-своєму, стає невідправленою зміною.
	link.Files = map[string]cloudKnown{}
	for _, f := range snap.Files {
		link.Files[f.Path] = cloudKnown{Hash: f.Hash, Size: f.Size}
	}
	link.Selection = snap.Selection
	link.moveBase(snap)
	link.Line = p.repo.Lineage(ctx, link.CloudID, snap)
	link.SyncedAt = time.Now()
	if whole {
		a.linkSynced(kind, id, link, snap)
	}
	if err := a.saveLink(kind, id, link); err != nil {
		return err
	}
	if kind == worldKindPack {
		return a.cloudVariantUpdated(id, snap)
	}
	return nil
}

// stageChanges качає нові файли в сцену й перевіряє їх; службові записи повертає байтами. lost — файли, яких у
// каталозі вже немає.
func (a *App) stageChanges(ctx context.Context, kind, id string, p *cloudPlan, root, stage string, changes []cloud.Change, merge []string) (writes []cloud.Write, meta map[string][]byte, lost []cloud.File, err error) {
	meta = map[string][]byte{}
	var list []cloud.Want
	var total, got int64
	seen := map[string]bool{}
	for _, c := range changes {
		if c.Action == cloud.ActionDelete || (c.Path[0] == '@' && !slices.Contains(metaNames, c.Path)) || seen[c.Remote.Hash] {
			continue
		}
		seen[c.Remote.Hash] = true
		total += c.Size
		list = append(list, cloud.Want{File: c.Remote, Dest: filepath.Join(stage, c.Remote.Hash)})
	}
	lost, err = p.repo.FetchAll(ctx, list, func(n int64) {
		got += n
		a.cloudProgress(kind, id, "download", got, total)
	})
	if err != nil {
		return nil, nil, nil, err
	}
	for _, c := range changes {
		if c.Action == cloud.ActionDelete {
			if c.Path[0] != '@' {
				writes = append(writes, cloud.Write{Path: c.Path})
			}
			continue
		}
		dest := filepath.Join(stage, c.Remote.Hash)
		if c.Path[0] == '@' {
			if !slices.Contains(metaNames, c.Path) {
				continue
			}
			if meta[c.Path], err = os.ReadFile(dest); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		if slices.ContainsFunc(lost, func(f cloud.File) bool { return f.Hash == c.Remote.Hash }) {
			continue
		}
		if dest, err = a.localContent(ctx, kind, p, root, stage, dest, c, slices.Contains(merge, c.Path)); err != nil {
			return nil, nil, nil, err
		}
		writes = append(writes, cloud.Write{Path: c.Path, From: dest})
		if c.Replaces != "" && !strings.EqualFold(c.Replaces, c.Path) {
			writes = append(writes, cloud.Write{Path: c.Replaces})
		}
	}
	// Картинки потрібні разом з описом вигляду, навіть якщо сам опис не змінився.
	if (meta[itemIcon] != nil || meta[itemBanner] != nil) && meta[itemLook] == nil {
		items, err := a.metaItems(kind, id, &cloudLink{Look: true})
		if err != nil {
			return nil, nil, nil, err
		}
		for _, it := range items {
			if it.Path == itemLook {
				meta[itemLook] = it.Data
			}
		}
	}
	return writes, meta, lost, nil
}

// localContent пристосовує скачаний файл до цього ПК: зливає параметри й повертає секрети сервера.
func (a *App) localContent(ctx context.Context, kind string, p *cloudPlan, root, stage, staged string, c cloud.Change, merge bool) (string, error) {
	merge = merge && c.Mergeable
	if !merge && kind != worldKindServer {
		return staged, nil
	}
	if st, err := os.Stat(staged); err != nil || (!merge && st.Size() >= 4<<20) {
		return staged, err
	}
	incoming, err := os.ReadFile(staged)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(c.Path))
	raw, err := os.ReadFile(abs)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	out := incoming
	if merge {
		base, err := p.repo.Content(ctx, cloud.File{Path: c.Path, Hash: p.base[c.Path], Size: p.sizes[c.Path]}, filepath.Join(stage, "base"))
		if err != nil {
			return "", err
		}
		mine, clean, err := secretFree(kind, c.Path, abs)
		if err != nil {
			return "", err
		}
		if !clean {
			mine = raw
		}
		out = multibuild.MergeParams(c.Path, base, incoming, mine)
	}
	if kind == worldKindServer && strings.Contains(string(out), secretMarker) {
		out = restoreSecrets(c.Path, out, raw)
	}
	if string(out) == string(incoming) {
		return staged, nil
	}
	dest := fmt.Sprintf("%s.%s.local", staged, cloud.HashBytes([]byte(c.Path))[:8])
	return dest, os.WriteFile(dest, out, 0o600)
}
