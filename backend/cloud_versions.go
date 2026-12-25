package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/cloud"
)

// Історія копії: версії, гілки пристроїв і порівняння між ними.

// CloudVersion — один збережений стан.
type CloudVersion struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Branch     string    `json:"branch,omitempty"`
	DeviceName string    `json:"deviceName,omitempty"`
	Build      string    `json:"build,omitempty"`
	Parent     string    `json:"parent,omitempty"`
	Merged     []string  `json:"merged,omitempty"`
	Size       int64     `json:"size,omitempty"`
	Files      int       `json:"files,omitempty"`
	Added      int       `json:"added,omitempty"`
	Updated    int       `json:"updated,omitempty"`
	Deleted    int       `json:"deleted,omitempty"`
	// Here — на цій версії стоїть збірка цього ПК.
	Here bool `json:"here,omitempty"`
}

// CloudBranch — остання версія однієї збірки на одному ПК.
type CloudBranch struct {
	ID         string    `json:"id"`
	DeviceName string    `json:"deviceName"`
	Build      string    `json:"build,omitempty"`
	Snapshot   string    `json:"snapshot"`
	At         time.Time `json:"at"`
	Mine       bool      `json:"mine,omitempty"`
	Latest     bool      `json:"latest,omitempty"`
	// State — як гілка співвідноситься зі збіркою цього ПК, а без неї — з найновішою версією.
	State cloud.Relation `json:"state"`
}

// CloudVersionsView — історія однієї копії, нове першим.
type CloudVersionsView struct {
	Versions []CloudVersion `json:"versions"`
	Branches []CloudBranch  `json:"branches"`
}

// describedVersions — для скількох найновіших версій показуються автор і кількість змін.
const describedVersions = 40

// CloudVersions читає історію копії. kind та id — збірка цього ПК, від якої рахується стан гілок; id "" — без неї.
func (a *App) CloudVersions(accountID, cloudID, kind, id string) (CloudVersionsView, error) {
	view := CloudVersionsView{Versions: []CloudVersion{}, Branches: []CloudBranch{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	repo, account, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return view, cloudErr(err)
	}
	var link *cloudLink
	if id != "" {
		if link, err = a.loadLink(kind, id); err != nil {
			return view, err
		}
		if link != nil && (link.CloudID != cloudID || link.Account != account) {
			link = nil
		}
	}
	heads, err := repo.Heads(ctx, cloudID)
	if err != nil {
		return view, cloudErr(err)
	}
	history, err := repo.History(ctx, cloudID)
	if err != nil {
		return view, cloudErr(err)
	}

	snaps := make([]*cloud.Snapshot, min(len(history), describedVersions))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range snaps {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			snaps[i], _ = repo.Snapshot(ctx, cloudID, history[i].ID)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return view, cloudErr(err)
	}
	byID := map[string]*cloud.Snapshot{}
	for _, s := range snaps {
		if s != nil {
			byID[s.ID] = s
		}
	}
	for i, h := range history {
		v := CloudVersion{ID: h.ID, At: h.At, Here: link != nil && link.Base == h.ID}
		if i < len(snaps) && snaps[i] != nil {
			s := snaps[i]
			v.Branch, v.DeviceName, v.Build, v.Parent, v.Merged = s.Device, s.DeviceName, s.Build, s.Parent, s.Merged
			v.Size, v.Files = s.Size(), len(s.Files)
			prev := byID[s.Parent]
			if prev == nil && i+1 < len(snaps) {
				prev = snaps[i+1]
			}
			for _, c := range cloud.Diff(prev, s) {
				switch c.Action {
				case cloud.ActionAdd:
					v.Added++
				case cloud.ActionDelete:
					v.Deleted++
				default:
					v.Updated++
				}
			}
		}
		view.Versions = append(view.Versions, v)
	}

	base, line, mine := "", []string(nil), ""
	if link != nil {
		base, line, mine = link.Base, a.cloudLine(ctx, repo, link), link.Branch
		if mine == "" && !link.SentAt.IsZero() { // відправлено до того, як збірка отримала власну гілку
			mine, _ = a.cloudDevice()
		}
	} else if len(heads) > 0 {
		base, line = heads[0].Snapshot, heads[0].Line
	}
	for i, h := range heads {
		otherLine := h.Line
		if len(otherLine) == 0 {
			if s, err := repo.Snapshot(ctx, cloudID, h.Snapshot); err == nil {
				otherLine = repo.Lineage(ctx, cloudID, s)
			}
		}
		rel, _ := cloud.Relate(base, line, h.Snapshot, otherLine)
		view.Branches = append(view.Branches, CloudBranch{ID: h.Device, DeviceName: h.DeviceName, Build: h.Build, Snapshot: h.Snapshot, At: h.At,
			Mine: mine != "" && h.Device == mine, Latest: i == 0, State: rel})
	}
	return view, nil
}

// CloudDiffView — відмінності версії від попередньої.
type CloudDiffView struct {
	// Against — з чим порівняно; "" — це перша версія.
	Against string             `json:"against,omitempty"`
	At      *time.Time         `json:"at,omitempty"`
	Changes []cloud.FileChange `json:"changes"`
}

// CloudVersionDiff порівнює версію з попередньою або з указаною.
func (a *App) CloudVersionDiff(accountID, cloudID, snapshot, against string) (CloudDiffView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	view := CloudDiffView{Changes: []cloud.FileChange{}}
	repo, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return view, cloudErr(err)
	}
	next, err := repo.Snapshot(ctx, cloudID, snapshot)
	if err != nil {
		return view, cloudErr(err)
	}
	var old *cloud.Snapshot
	for _, id := range []string{against, next.Parent, olderVersion(ctx, repo, cloudID, snapshot)} {
		if id == "" {
			continue
		}
		if old, err = repo.Snapshot(ctx, cloudID, id); err == nil {
			break
		}
		if !errors.Is(err, cloud.ErrNotFound) {
			return view, cloudErr(err)
		}
	}
	if old != nil {
		view.Against, view.At = old.ID, &old.At
	}
	view.Changes = append(view.Changes, cloud.Diff(old, next)...)
	return view, nil
}

// olderVersion — найближча за часом давніша версія: попередню могло прибрати очищення.
func olderVersion(ctx context.Context, repo *cloud.Repo, cloudID, snapshot string) string {
	history, err := repo.History(ctx, cloudID)
	if err != nil {
		return ""
	}
	i := slices.IndexFunc(history, func(h cloud.HistoryEntry) bool { return h.ID == snapshot })
	if i < 0 || i+1 >= len(history) {
		return ""
	}
	return history[i+1].ID
}

// localSide у CloudFileDiffRequest означає файл цього ПК.
const localSide = "local"

// CloudFileDiffRequest — який файл і які дві версії порівняти. Old і New — ID версії, "local" або "" (файлу немає).
type CloudFileDiffRequest struct {
	Account string `json:"account"`
	CloudID string `json:"cloudId"`
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Path    string `json:"path"`
	Old     string `json:"old"`
	New     string `json:"new"`
}

// CloudFileDiffView — порівняння рядками; Binary — файл не текстовий або завеликий.
type CloudFileDiffView struct {
	Binary bool               `json:"binary,omitempty"`
	Lines  []cloud.LineChange `json:"lines"`
}

// CloudFileDiff показує, що змінилось усередині текстового файлу.
func (a *App) CloudFileDiff(q CloudFileDiffRequest) (CloudFileDiffView, error) {
	view := CloudFileDiffView{Lines: []cloud.LineChange{}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, _, err := a.cloudRepo(ctx, q.Account)
	if err != nil {
		return view, cloudErr(err)
	}
	read := func(side string) ([]byte, error) {
		switch side {
		case "":
			return nil, nil
		case localSide:
			return a.localText(q.Kind, q.ID, q.Path)
		}
		snap, err := repo.Snapshot(ctx, q.CloudID, side)
		if err != nil {
			return nil, err
		}
		f, ok := snap.Index()[q.Path]
		if !ok {
			return nil, nil
		}
		if f.Size > cloud.MaxText {
			return nil, errNotText
		}
		return repo.Content(ctx, f, filepath.Join(a.cloudDir(), "diff"))
	}
	old, err := read(q.Old)
	var next []byte
	if err == nil {
		next, err = read(q.New)
	}
	if errors.Is(err, errNotText) || (err == nil && (!cloud.IsText(old) || !cloud.IsText(next))) {
		view.Binary = true
		return view, nil
	}
	if err != nil {
		return view, cloudErr(err)
	}
	view.Lines = cloud.DiffText(old, next)
	for i := range view.Lines {
		view.Lines[i].Text = strings.ReplaceAll(view.Lines[i].Text, secretMarker, "•••")
	}
	return view, nil
}

var errNotText = errors.New("не текст")

// localText — файл цього ПК у тому вигляді, в якому він іде в хмару: без паролів.
func (a *App) localText(kind, id, rel string) ([]byte, error) {
	if rel == "" {
		return nil, errNotText
	}
	if rel[0] == '@' {
		items, err := a.metaItems(kind, id, &cloudLink{Look: true, Settings: true})
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if it.Path == rel {
				return it.Data, nil
			}
		}
		return nil, nil
	}
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return nil, err
	}
	if cloudHidden(kind, rel) {
		return nil, errNotText
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	st, err := r.Stat(filepath.FromSlash(rel))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > cloud.MaxText {
		return nil, errNotText
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if data, ok, err := secretFree(kind, rel, abs); ok || err != nil {
		return data, err
	}
	return os.ReadFile(abs)
}
