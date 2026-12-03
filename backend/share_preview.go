// Поділитися збіркою / сервером (фаза J плану): повне копіювання друзям через P2P.
package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/share"
)

// SharePreviewItem — один мод / ресурспак / шейдер / плагін у передачі.
type SharePreviewItem struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Category  string `json:"category"`
	Disabled  bool   `json:"disabled,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	Title     string `json:"title,omitempty"`
	IconURL   string `json:"iconUrl,omitempty"`
	Slug      string `json:"slug,omitempty"`
}

// SharePreviewGroup — підсумок за категорією (моди, конфіги, світи…).
type SharePreviewGroup struct {
	Key   string `json:"key"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// SharePreviewView — що всередині передачі.
type SharePreviewView struct {
	SID       string              `json:"sid"`
	Kind      string              `json:"kind"`
	Files     int                 `json:"files"`
	Bytes     int64               `json:"bytes"`
	Groups    []SharePreviewGroup `json:"groups"`
	Items     []SharePreviewItem  `json:"items"`
	CDNFiles  int                 `json:"cdnFiles"`
	CDNBytes  int64               `json:"cdnBytes"`
	Truncated bool                `json:"truncated,omitempty"`
	Meta      map[string]string   `json:"meta,omitempty"`
}

const sharePreviewMaxItems = 1500

var (
	sharePreviewMu    sync.Mutex
	sharePreviewCache = map[string]SharePreviewView{}
)

// sharePreviewGroup — категорія файлу для підсумку.
func sharePreviewGroup(kind, rel string) string {
	top := shareTopDir(rel)
	switch {
	case shareContentDirs[top], top == "config":
		return top
	case top == "saves", kind == share.KindServer && strings.HasPrefix(top, "world"):
		return "worlds"
	}
	return "other"
}

// buildSharePreview — список вмісту з маніфесту (без мережі).
func buildSharePreview(sid string, m *share.Manifest) SharePreviewView {
	v := SharePreviewView{SID: sid, Kind: m.Kind, Files: len(m.Files), Bytes: m.TotalBytes, Meta: shareCardMeta(m.Meta)}
	groups := map[string]*SharePreviewGroup{}
	var order []string
	for _, f := range m.Files {
		if shareTopDir(f.Path) == share.SharedIconDir {
			continue
		}
		g := sharePreviewGroup(m.Kind, f.Path)
		if groups[g] == nil {
			groups[g] = &SharePreviewGroup{Key: g}
			order = append(order, g)
		}
		groups[g].Files++
		groups[g].Bytes += f.Size
		if f.Src != nil {
			v.CDNFiles++
			v.CDNBytes += f.Size
		}
		top := shareTopDir(f.Path)
		if !shareContentDirs[top] || !shareContentFile(f.Path) || strings.Count(f.Path, "/") > 1 {
			continue
		}
		if len(v.Items) >= sharePreviewMaxItems {
			v.Truncated = true
			continue
		}
		name := f.Path[strings.LastIndexByte(f.Path, '/')+1:]
		it := SharePreviewItem{Path: f.Path, Name: name, Size: f.Size, Category: top,
			Disabled: strings.HasSuffix(strings.ToLower(name), ".disabled")}
		if f.Src != nil {
			it.ProjectID = f.Src.Modrinth
		}
		v.Items = append(v.Items, it)
	}
	for _, k := range order {
		v.Groups = append(v.Groups, *groups[k])
	}
	return v
}

// enrichSharePreview — назви й іконки з Modrinth (напряму, не через VPS).
func (a *App) enrichSharePreview(v *SharePreviewView) {
	if a.modrinth == nil {
		return
	}
	seen := map[string]bool{}
	var ids []string
	for _, it := range v.Items {
		if it.ProjectID != "" && !seen[it.ProjectID] {
			seen[it.ProjectID] = true
			ids = append(ids, it.ProjectID)
		}
	}
	if len(ids) == 0 {
		return
	}
	ch := make(chan map[string]*api.ModrinthProjectInfo, 1)
	go func() {
		defer crashguard.Recover("sharePreviewProjects")
		info, err := a.modrinth.GetProjectsBatch(ids)
		if err != nil {
			info = nil
		}
		ch <- info
	}()
	var info map[string]*api.ModrinthProjectInfo
	select {
	case info = <-ch:
	case <-time.After(15 * time.Second):
	}
	for i := range v.Items {
		if p := info[v.Items[i].ProjectID]; p != nil {
			v.Items[i].Title, v.Items[i].IconURL, v.Items[i].Slug = cleanNotifyText(p.Title), p.IconURL, p.Slug
		}
	}
}

// SharePreview — що всередині передачі (моди з іконками, ресурспаки, конфіги, світи) ДО прийняття.
func (a *App) SharePreview(encoded, fromAccountID string) (SharePreviewView, error) {
	card, err := parseShareCard(encoded)
	if err != nil {
		return SharePreviewView{}, err
	}
	sharePreviewMu.Lock()
	if v, ok := sharePreviewCache[card.SID]; ok {
		sharePreviewMu.Unlock()
		return v, nil
	}
	sharePreviewMu.Unlock()
	if a.p2pDisabled() {
		return SharePreviewView{}, errP2PDisabled()
	}
	if tag := a.shareDeviceTag(); tag != "" && card.Dev == tag {
		return SharePreviewView{}, errShareSelf()
	}
	if _, ok := shareFriendSet(a.socialService())[fromAccountID]; !ok {
		return SharePreviewView{}, errShareNotFriend
	}
	var m *share.Manifest
	if sm, err := share.LoadStageManifest(a.shareStageDir(card.MID)); err == nil && sm.ID() == card.MID {
		m = sm
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), shareConnectTimeout)
		defer cancel()
		dial, err := a.shareDialer(ctx, card)
		if err != nil {
			return SharePreviewView{}, err
		}
		dl := share.NewDownloader(share.Options{Dial: dial, Key: card.Key, StageDir: a.shareStageDir(card.MID),
			ExpectManifestID: card.MID, ExpectBytes: card.Bytes, ExpectFiles: card.Files})
		m, err = dl.Preview(ctx)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				err = errors.New("відправник не відповідає — можливо, він закрив доступ")
			}
			return SharePreviewView{}, err
		}
	}
	v := buildSharePreview(card.SID, m)
	a.enrichSharePreview(&v)
	sharePreviewMu.Lock()
	if len(sharePreviewCache) > 50 {
		sharePreviewCache = map[string]SharePreviewView{}
	}
	sharePreviewCache[card.SID] = v
	sharePreviewMu.Unlock()
	return v, nil
}
