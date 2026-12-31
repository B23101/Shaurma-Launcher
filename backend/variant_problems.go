package main

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/multibuild"
)

// VariantProblem — один файл основи, якого варіант не отримав, і чому.
type VariantProblem struct {
	// Kind: missing — файл зник із теки варіанта; skipped — варіант має власний такий мод; failed — збирання зупинила помилка.
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	HasIcon bool   `json:"hasIcon,omitempty"`
	// Own — власний файл варіанта з тим самим модом.
	Own        string `json:"own,omitempty"`
	OwnVersion string `json:"ownVersion,omitempty"`
	// Reason — для failed: busy | denied | virus | full | gone | changed | other. Detail — текст системи.
	Reason string `json:"reason,omitempty"`
	Detail string `json:"detail,omitempty"`
}

var variantErrs sync.Map // ID -> VariantProblem: чим закінчилося останнє невдале збирання

func (a *App) rememberVariantErr(id string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	if err == nil {
		if _, had := variantErrs.LoadAndDelete(id); had {
			a.emit("multi:changed", a.groupOf(id))
		}
		return
	}
	out := VariantProblem{Kind: "failed", Reason: assembleReason(err), Detail: err.Error()}
	var fe *multibuild.FileError
	if errors.As(err, &fe) {
		out.Path, out.Detail = fe.Path, fe.Err.Error()
	}
	variantErrs.Store(id, out)
	a.emit("multi:changed", a.groupOf(id))
}

func assembleReason(err error) string {
	var no syscall.Errno
	if runtime.GOOS == "windows" && errors.As(err, &no) {
		switch no {
		case 32, 33: // ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION
			return "busy"
		case 225, 226: // ERROR_VIRUS_INFECTED, ERROR_VIRUS_DELETED
			return "virus"
		case 39, 112: // ERROR_HANDLE_DISK_FULL, ERROR_DISK_FULL
			return "full"
		}
	}
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "denied"
	case errors.Is(err, fs.ErrNotExist):
		return "gone"
	case errors.Is(err, multibuild.ErrChanged):
		return "changed"
	}
	return "other"
}

// variantProblems — чого варіант не отримав від основи. Назви й версії модів беруться з файлів основи.
func (a *App) variantProblems(p custompack.Pack, lock multibuild.Lock) []VariantProblem {
	var out []VariantProblem
	if v, ok := variantErrs.Load(p.ID); ok {
		out = append(out, v.(VariantProblem))
	}
	_, missing := lock.Problems()
	for _, rel := range missing {
		out = append(out, VariantProblem{Kind: "missing", Path: rel})
	}
	for _, rel := range lock.Skipped {
		out = append(out, VariantProblem{Kind: "skipped", Path: rel})
	}
	base := a.gameDir(p.Multi.Parent)
	ids := map[string]bool{}
	modOf := make([]string, len(out))
	for i := range out {
		x := &out[i]
		if x.Path == "" || multibuild.Category(x.Path) != multibuild.CatMods {
			continue
		}
		file := filepath.Join(base, filepath.FromSlash(x.Path))
		if a.modMgr != nil {
			x.Name, x.Version, x.HasIcon, _ = a.modMgr.Describe(file)
		}
		if x.Kind == "failed" {
			continue
		}
		if modOf[i] = lock.Files[x.Path].ModID; modOf[i] == "" {
			modOf[i] = mods.JarID(file)
		}
		if modOf[i] != "" {
			ids[modOf[i]] = true
		}
	}
	dir := a.gameDir(p.ID)
	twins := multibuild.OwnTwins(dir, mods.JarID, ids)
	for i := range out {
		own := twins[modOf[i]]
		if modOf[i] == "" || len(own) == 0 {
			continue
		}
		slices.Sort(own)
		out[i].Own = strings.TrimPrefix(own[0], multibuild.CatMods+"/")
		if a.modMgr != nil {
			_, out[i].OwnVersion, _, _ = a.modMgr.Describe(filepath.Join(dir, filepath.FromSlash(own[0])))
		}
	}
	// Власний мод уже прибрали: наступне оновлення візьме мод з основи, вирішувати нічого.
	return slices.DeleteFunc(out, func(x VariantProblem) bool { return x.Kind == "skipped" && x.Own == "" })
}

// ResolveOwnMod — у варіанті стоїть власний мод, який є і в основі: узяти той, що в основі (take), або лишити
// свій і більше не брати. Замінений файл лишається в теці замінених.
func (a *App) ResolveOwnMod(id, path string, take bool) error {
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	rulesMu.Lock()
	defer rulesMu.Unlock()
	p, rules, err := a.heir(id)
	if err != nil {
		return err
	}
	rel, err := multibuild.CleanRel(path)
	if err != nil {
		return err
	}
	modID := multibuild.LoadLock(a.gameDir(id)).Files[rel].ModID
	if modID == "" {
		modID = mods.JarID(filepath.Join(a.gameDir(p.Multi.Parent), filepath.FromSlash(rel)))
	}
	if modID == "" {
		return errors.New("мод не знайдено в основі")
	}
	if !take {
		rules.Mods = slices.DeleteFunc(rules.Mods, func(m multibuild.ModRule) bool { return strings.EqualFold(m.ModID, modID) })
		rules.Mods = append(rules.Mods, multibuild.ModRule{ModID: modID, Mode: multibuild.ModeOff})
		return a.applyRules(p, rules)
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	v := a.variantEngine(p)
	if err := v.PreferParent(rel, modID); err != nil {
		return err
	}
	_, err = a.runAssemble(p.ID, v)
	a.invalidateModUpdateCache(id)
	return err
}
