package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/multibuild"
	"shaurma-launcher-backend/internal/safedel"
)

// Створення збірок і серверів із хмарних копій.

// cloudCopy — конкретний стан однієї хмарної копії.
type cloudCopy struct {
	id   string
	snap *cloud.Snapshot
}

// fetchedCopy — завантажена копія: тека файлів і службові записи.
type fetchedCopy struct {
	staging, files string
	meta           map[string][]byte
}

// cloudSnapshot читає вказаний стан копії; "" — найновіший.
func cloudSnapshot(ctx context.Context, repo *cloud.Repo, cloudID, snapshot string) (*cloud.Snapshot, error) {
	if snapshot == "" {
		head, err := repo.Latest(ctx, cloudID)
		if err != nil {
			return nil, err
		}
		if head == nil {
			return nil, cloud.ErrNotFound
		}
		snapshot = head.Snapshot
	}
	return repo.Snapshot(ctx, cloudID, snapshot)
}

// cloudVariantsOf — варіанти хмарної мультизбірки, основа завжди раніше за тих, хто від неї залежить.
func cloudVariantsOf(ctx context.Context, repo *cloud.Repo, rootID string) ([]cloudCopy, error) {
	builds, err := repo.Builds(ctx)
	if err != nil {
		return nil, err
	}
	var out []cloudCopy
	parents := map[string]string{}
	for _, b := range builds {
		if b.Kind != cloud.KindBuild || b.Meta[metaVariantOf] != rootID {
			continue
		}
		snap, err := cloudSnapshot(ctx, repo, b.ID, "")
		if err != nil {
			return nil, err
		}
		out = append(out, cloudCopy{b.ID, snap})
		parents[b.ID] = snap.Meta[metaVariantParent]
	}
	depth := func(id string) (n int) {
		for ; parents[id] != "" && n <= maxVariantDepth; id = parents[id] {
			n++
		}
		return n
	}
	order := func(c cloudCopy) int {
		n, _ := strconv.Atoi(c.snap.Meta[metaVariantOrder])
		return n
	}
	slices.SortStableFunc(out, func(x, y cloudCopy) int {
		return cmp.Or(depth(x.id)-depth(y.id), order(x)-order(y), strings.Compare(x.snap.Name, y.snap.Name))
	})
	return out, nil
}

// fetchCopy качає копію в сцену. Сцена лишається після обриву: повторна спроба продовжить зі скачаного.
func (a *App) fetchCopy(ctx context.Context, repo *cloud.Repo, stage string, c cloudCopy, progress func(int64)) (fetchedCopy, error) {
	out := fetchedCopy{staging: filepath.Join(a.cloudDir(), "install", stage+c.id+"-"+c.snap.ID), meta: map[string][]byte{}}
	out.files = filepath.Join(out.staging, "files")
	var list []cloud.Want
	for _, f := range c.snap.Files {
		special := f.Path[0] == '@'
		dest := filepath.Join(out.files, filepath.FromSlash(f.Path))
		if special {
			if !slices.Contains(metaNames, f.Path) {
				continue
			}
			dest = filepath.Join(out.staging, f.Path)
		}
		list = append(list, cloud.Want{File: f, Dest: dest})
	}
	lost, err := repo.FetchAll(ctx, list, progress)
	if err != nil {
		return out, err
	}
	a.cloudLostFiles(c.snap.Name, lost)
	for _, w := range list {
		if w.File.Path[0] != '@' {
			continue
		}
		data, err := os.ReadFile(w.Dest)
		if err != nil {
			return out, err
		}
		out.meta[w.File.Path] = data
	}
	return out, os.MkdirAll(out.files, 0o755)
}

func (a *App) checkInstallSpace(size int64) error {
	if free := shareFreeSpace(a.cfg.InstancesDir()); free >= 0 && free < size+(256<<20) {
		return fmt.Errorf("на диску замало місця: копія займає %d МБ", size>>20+1)
	}
	return nil
}

// installProgress рахує спільний прогрес кількох копій однієї дії.
func (a *App) installProgress(cloudID string, total int64) func(int64) {
	var got int64
	return func(n int64) {
		got += n
		a.cloudProgress("install", cloudID, "download", got, total)
	}
}

// installCopy створює збірку чи сервер із копії та прив'язує до неї. places — хмарний ID -> місцевий
// для тих копій, які вже створено в цій самій дії.
func (a *App) installCopy(ctx context.Context, repo *cloud.Repo, account string, c cloudCopy, places map[string]string, progress func(int64)) (string, error) {
	got, err := a.fetchCopy(ctx, repo, "", c, progress)
	if err != nil {
		return "", err
	}
	kind, id, err := a.createFromSnapshot(c.snap, got.files, account, places)
	if err != nil {
		return "", err
	}
	if err := a.applyMeta(kind, id, got.meta); err != nil {
		log.Printf("[cloud] вигляд і налаштування: %v", err)
	}
	link := &cloudLink{V: 1, Account: account, Email: a.cloudEmail(account), CloudID: c.id, Base: c.snap.ID, Selection: c.snap.Selection,
		Look: got.meta[itemLook] != nil, Settings: got.meta[itemSettings] != nil, Files: map[string]cloudKnown{}}
	if kind == worldKindPack {
		a.fixVariantName(id)
		if p, ok := a.customPacks.Get(id); ok && p.Multi != nil && !p.Multi.Root {
			link.Group = c.snap.Meta[metaVariantOf]
		}
	}
	for _, f := range c.snap.Files {
		link.Files[f.Path] = cloudKnown{Hash: f.Hash, Size: f.Size}
	}
	link.Line = repo.Lineage(ctx, c.id, c.snap)
	a.linkSynced(kind, id, link, c.snap)
	if err := a.saveLink(kind, id, link); err != nil {
		return "", err
	}
	_ = safedel.RemoveAll(got.staging)
	a.emit("builds:changed", id)
	return id, nil
}

// CloudInstall створює на цьому ПК збірку чи сервер із хмарної копії та повертає її ID. Нова збірка одразу
// прив'язана до копії, навіть якщо тут уже є інші з неї: усі вони відправляють і отримують одне й те саме.
// Разом із головною збіркою мультизбірки створюються її варіанти. snapshot "" — найновіший стан; давніший
// стан береться лише для самої копії. Варіант, головної якого на цьому ПК немає, стає самостійною збіркою.
func (a *App) CloudInstall(accountID, cloudID, snapshot string) (newID string, err error) {
	ctx, done, err := startJob("install/" + cloudID)
	if err != nil {
		return "", err
	}
	defer done()
	repo, account, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return "", cloudErr(err)
	}
	snap, err := cloudSnapshot(ctx, repo, cloudID, snapshot)
	if err != nil {
		return "", cloudErr(err)
	}
	if err := a.copyBusyErr(ctx, repo, cloudID, snap.Meta); err != nil {
		return "", err
	}
	if root := snap.Meta[metaVariantOf]; root != "" && a.cloudLocal(account, root) == "" {
		return a.extractCopy(ctx, repo, cloudCopy{cloudID, snap})
	}
	var variants []cloudCopy
	if snapshot == "" && snap.Kind == cloud.KindBuild && snap.Meta[metaVariantOf] == "" {
		if variants, err = cloudVariantsOf(ctx, repo, cloudID); err != nil {
			return "", cloudErr(err)
		}
	}
	finish := a.beginCloudTask("install", cloudID, actCloudDown, snap.Name)
	defer func() { finish(err, false) }()
	total := snap.Size()
	for _, v := range variants {
		total += v.snap.Size()
	}
	if err := a.checkInstallSpace(total); err != nil {
		return "", err
	}
	progress := a.installProgress(cloudID, total)
	id, err := a.installCopy(ctx, repo, account, cloudCopy{cloudID, snap}, nil, progress)
	if err != nil {
		return "", cloudErr(err)
	}
	places := map[string]string{cloudID: id}
	var failed []string
	for _, v := range variants {
		vid, err := a.installCopy(ctx, repo, account, v, places, progress)
		if ctx.Err() != nil {
			return id, cloudErr(ctx.Err())
		}
		if err != nil {
			failed = append(failed, fmt.Sprintf("«%s»: %v", v.snap.Meta[metaVariant], cloudErr(err)))
			continue
		}
		places[v.id] = vid
	}
	a.emit("cloud:changed", nil)
	if len(failed) > 0 {
		return id, errors.New("головну збірку взято, але не всі варіанти — " + strings.Join(failed, "; "))
	}
	return id, nil
}

// CloudExtract робить із варіанта хмарної мультизбірки окрему повну збірку без прив'язки до хмари.
func (a *App) CloudExtract(accountID, cloudID string) (string, error) {
	ctx, done, err := startJob("install/" + cloudID)
	if err != nil {
		return "", err
	}
	defer done()
	repo, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return "", cloudErr(err)
	}
	snap, err := cloudSnapshot(ctx, repo, cloudID, "")
	if err != nil {
		return "", cloudErr(err)
	}
	if err := a.copyBusyErr(ctx, repo, cloudID, snap.Meta); err != nil {
		return "", err
	}
	return a.extractCopy(ctx, repo, cloudCopy{cloudID, snap})
}

// extractCopy складає файли варіанта разом з успадкованими від його основ і створює з них звичайну збірку.
func (a *App) extractCopy(ctx context.Context, repo *cloud.Repo, c cloudCopy) (id string, err error) {
	finish := a.beginCloudTask("install", c.id, actCloudDown, c.snap.Name)
	defer func() { finish(err, false) }()

	chain := []cloudCopy{c}
	seen := map[string]bool{c.id: true}
	for len(chain) <= maxVariantDepth {
		parent := chain[0].snap.Meta[metaVariantParent]
		if parent == "" || seen[parent] {
			break
		}
		seen[parent] = true
		snap, err := cloudSnapshot(ctx, repo, parent, "")
		if errors.Is(err, cloud.ErrNotFound) {
			break // основу прибрали з хмари: лишаються файли, які є в самому варіанті
		}
		if err != nil {
			return "", cloudErr(err)
		}
		chain = append([]cloudCopy{{parent, snap}}, chain...)
	}
	var total int64
	for _, x := range chain {
		total += x.snap.Size()
	}
	if err := a.checkInstallSpace(total); err != nil {
		return "", err
	}
	progress := a.installProgress(c.id, total)
	got := make([]fetchedCopy, len(chain))
	for i, x := range chain {
		if got[i], err = a.fetchCopy(ctx, repo, "alone-", x, progress); err != nil {
			return "", cloudErr(err)
		}
	}
	defer func() {
		for _, g := range got {
			_ = safedel.RemoveAll(g.staging)
		}
	}()
	for i := 1; i < len(chain); i++ {
		if err := a.inheritInto(ctx, got[i].files, got[i-1].files, chain[i-1].id, chain[i].snap); err != nil {
			return "", cloudErr(err)
		}
	}
	last := got[len(got)-1]
	if err := os.RemoveAll(filepath.Join(last.files, multibuild.ServiceDir)); err != nil {
		return "", err
	}
	pack, err := a.CreateCustomPack(CustomPackFormParams{Name: a.freeName(worldKindPack, "", c.snap.Name), MCVersion: c.snap.Meta["mc"],
		Loader: c.snap.Meta["loader"], LoaderVersion: c.snap.Meta["loaderVersion"], Color: c.snap.Meta["color"]})
	if err != nil {
		return "", err
	}
	if err := copyTree(last.files, a.gameDir(pack.ID)); err != nil {
		return "", err
	}
	if err := a.applyMeta(worldKindPack, pack.ID, last.meta); err != nil {
		log.Printf("[cloud] вигляд і налаштування: %v", err)
	}
	if err := a.setOrigin(pack.ID, baseName(c.snap.Name), c.snap.Meta[metaVariant]); err != nil {
		return "", err
	}
	a.emit("builds:changed", pack.ID)
	return pack.ID, nil
}

// inheritInto дописує у файли варіанта те, що за його правилами приходить від основи.
func (a *App) inheritInto(ctx context.Context, dir, parentDir, parentID string, snap *cloud.Snapshot) error {
	var rules multibuild.Rules
	if json.Unmarshal([]byte(snap.Meta[metaVariantRules]), &rules) != nil {
		return nil // копія без правил повна сама по собі
	}
	rules.Parent, rules.Once, rules.Storage = parentID, nil, multibuild.StorageCopy
	if rules.Categories == nil || !rules.Inherits() || rulesPaths(rules) != nil {
		return nil
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	if err := multibuild.SaveRules(dir, rules); err != nil {
		return err
	}
	v := multibuild.Variant{Store: a.multiStore(), GameDir: dir, ParentDir: parentDir, ParentID: parentID,
		ModID: mods.JarID, Ctx: ctx, Free: a.variantSpace}
	if _, err := v.Assemble(); err != nil {
		return err
	}
	return multibuild.DetachAll(dir)
}
