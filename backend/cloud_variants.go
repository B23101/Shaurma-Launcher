package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/multibuild"
)

// Варіанти в хмарі: кожен лежить окремою повною копією (однакові файли Диск зберігає один раз).
// Відправлений разом із головною входить у її хмарну мультизбірку: в описі записано, чий це варіант,
// від кого й за якими правилами він оновлюється. Відправлений окремо — самостійна копія з позначкою, з чого він виріс.

const (
	metaVariant       = "variant"       // назва варіанта
	metaVariantOf     = "variantOf"     // хмарний ID головної збірки
	metaVariantParent = "variantParent" // хмарний ID основи
	metaVariantRules  = "variantRules"
	metaVariantOrder  = "variantOrder"
	metaOrigin        = "origin"        // назва збірки, з якої виросла самостійна копія
	metaOriginVariant = "originVariant" // яким її варіантом вона була
)

// cloudVariantMeta — опис місця копії в мультизбірці: частина хмарної мультизбірки або самостійна копія.
func (a *App) cloudVariantMeta(p custompack.Pack, link *cloudLink) map[string]string {
	origin := func(name, variant string) map[string]string {
		return map[string]string{metaOrigin: name, metaOriginVariant: variant}
	}
	if p.Multi == nil || p.Multi.Root {
		if p.OriginName == "" {
			return nil
		}
		return origin(p.OriginName, p.OriginVariant)
	}
	root, ok := a.customPacks.Get(p.Multi.Group)
	if !ok {
		return nil
	}
	cloudID := func(id string) string {
		if l, err := a.loadLink(worldKindPack, id); id != "" && err == nil && l != nil && l.Account == link.Account {
			return l.CloudID
		}
		return ""
	}
	if link.Group == "" || link.Group != cloudID(root.ID) {
		return origin(baseName(root.Name), p.Multi.Label)
	}
	out := map[string]string{metaVariant: p.Multi.Label, metaVariantOf: link.Group, metaVariantOrder: strconv.Itoa(p.Multi.Order)}
	if parent := cloudID(p.Multi.Parent); parent != "" {
		if rules, ok := multibuild.LoadRules(a.gameDir(p.ID)); ok {
			if data, err := json.Marshal(rules); err == nil {
				out[metaVariantParent], out[metaVariantRules] = parent, string(data)
			}
		}
	}
	return out
}

// joinCloudGroup приєднує варіант, який відправляється разом із головною, до її хмарної мультизбірки.
func (a *App) joinCloudGroup(id string, link *cloudLink) error {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil || p.Multi.Root {
		return nil
	}
	root, err := a.loadLink(worldKindPack, p.Multi.Group)
	if err != nil {
		return err
	}
	if root == nil || root.Account != link.Account || root.Base == "" {
		return errors.New("варіант не відправлено: спершу має відправитись головна збірка")
	}
	link.Group = root.CloudID
	return nil
}

// setOrigin підписує самостійну збірку: варіантом якої збірки вона була.
func (a *App) setOrigin(id, name, variant string) error {
	_, _, err := a.customPacks.Update(id, func(x *custompack.Pack) error {
		x.OriginName, x.OriginVariant = custompack.CleanText(name, 80, false), custompack.CleanText(variant, 40, false)
		return nil
	})
	return err
}

// cloudLocal — збірка цього ПК, прив'язана до хмарної копії.
func (a *App) cloudLocal(account, cloudID string) string {
	if cloudID == "" {
		return ""
	}
	if first, _ := a.cloudLocals(account); a.isCustomPack(first[cloudID]) {
		return first[cloudID]
	}
	return ""
}

// cloudRules — правила з копії, перевірені й прив'язані до вказаної основи.
func (a *App) cloudRules(snap *cloud.Snapshot, parent string) (multibuild.Rules, bool) {
	var rules multibuild.Rules
	if parent == "" || json.Unmarshal([]byte(snap.Meta[metaVariantRules]), &rules) != nil {
		return rules, false
	}
	rules.Parent, rules.Once = parent, nil
	if rules.Categories == nil || !rules.Inherits() || rulesPaths(rules) != nil {
		return rules, false
	}
	if !a.sharedStorageOK() {
		rules.Storage = multibuild.StorageCopy
	}
	return rules, true
}

// createCloudVariant встановлює копію варіантом головної збірки, яка вже є на цьому ПК.
// parent — місцева основа варіанта; "" — без зв'язку з основою.
func (a *App) createCloudVariant(snap *cloud.Snapshot, files, root, parent string) (string, error) {
	root = a.groupOf(root)
	name, err := cleanLabel(snap.Meta[metaVariant])
	if err != nil {
		name = baseName(snap.Name)
	}
	label := name
	for i := 2; a.labelTaken(root, label, ""); i++ {
		label = fmt.Sprintf("%s (%d)", name, i)
	}
	id, err := a.createVariantNow(CreateVariantRequest{Parent: root, Label: label, Empty: true,
		MCVersion: snap.Meta["mc"], Loader: snap.Meta["loader"], LoaderVersion: snap.Meta["loaderVersion"]})
	if err != nil {
		return "", err
	}
	if err := a.fillCloudVariant(id, root, parent, snap, files); err != nil {
		if terr := a.trashVariant(id); terr != nil {
			return "", fmt.Errorf("%w (%v)", err, terr)
		}
		return "", err
	}
	return id, nil
}

func (a *App) fillCloudVariant(id, root, parent string, snap *cloud.Snapshot, files string) error {
	if err := copyTree(files, a.gameDir(id)); err != nil {
		return err
	}
	if parent == "" || a.groupOf(parent) != root || parent == id {
		return nil
	}
	rules, ok := a.cloudRules(snap, parent)
	if !ok {
		return nil
	}
	p, _, err := a.customPacks.Update(id, func(x *custompack.Pack) error { x.Multi.Parent = parent; return nil })
	if err != nil {
		return err
	}
	// Однакові з основою файли стають успадкованими, відмінні лишаються власними.
	if err := a.applyRules(p, rules); err != nil {
		return err
	}
	if err := multibuild.AcceptOwn(a.gameDir(id)); err != nil {
		return err
	}
	return a.rejoinShared(id, root)
}

// rejoinShared: однакові налаштування гри цього ПК важливіші за ті, що приїхали з копією.
func (a *App) rejoinShared(id, root string) error {
	multiMu.Lock()
	defer multiMu.Unlock()
	for path := range multibuild.LoadShared(a.gameDir(root)).Files {
		if err := a.multiGroup(root).Join(path, id); err != nil {
			return err
		}
	}
	return nil
}

// cloudVariantUpdated — після повного оновлення варіант бере й правила з копії: інакше прибране
// на іншому ПК поверталося б від основи.
func (a *App) cloudVariantUpdated(id string, snap *cloud.Snapshot) error {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil || p.Multi.Root {
		return nil
	}
	a.fixVariantName(id)
	if p.Multi.Parent == "" {
		return nil
	}
	if rules, ok := a.cloudRules(snap, p.Multi.Parent); ok {
		if old, had := multibuild.LoadRules(a.gameDir(id)); had {
			rules.Once = old.Once
		}
		if err := a.applyRules(p, rules); err != nil {
			return err
		}
	}
	if _, missing := multibuild.LoadLock(a.gameDir(id)).Problems(); len(missing) > 0 {
		return a.resolveMissing(id, "", false)
	}
	return nil
}

// fixVariantName — назва варіанта завжди «<головна> · <варіант>», що б не записала копія з іншого ПК.
func (a *App) fixVariantName(id string) {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil || p.Multi.Root {
		return
	}
	root, ok := a.customPacks.Get(p.Multi.Group)
	want := baseName(root.Name) + " · " + p.Multi.Label
	if !ok || p.Name == want {
		return
	}
	_, _, _ = a.customPacks.Update(id, func(x *custompack.Pack) error { x.Name = want; return nil })
}
