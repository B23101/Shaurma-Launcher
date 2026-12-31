package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/model"
)

// buildSkinSnapshot — збережений вигляд акаунта ДО застосування пресета.
type buildSkinSnapshot struct {
	AccountID      string `json:"accountId"`
	BuildID        string `json:"buildId"`
	PresetID       string `json:"presetId"`
	SkinPNG        string `json:"skinPng,omitempty"`
	Slim           bool   `json:"slim"`
	CapeID         string `json:"capeId,omitempty"`
	HasCape        bool   `json:"hasCape"`
	HasShaurmaCape bool   `json:"hasShaurmaCape,omitempty"`
	ShaurmaSkin    bool   `json:"shaurmaSkin,omitempty"`
	ShaurmaSource  string `json:"shaurmaSource,omitempty"`
	ShaurmaCapeID  string `json:"shaurmaCapeId,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
}

// skinSnapshotsDir — тека снапшотів (поруч зі skins/, переживає чистку cache/).
func (a *App) skinSnapshotsDir() string {
	return filepath.Join(a.cfg.Dir(), "skin-snapshots")
}

// skinSnapshotPath — шлях до снапшота конкретної (акаунт, збірка) пари.
func (a *App) skinSnapshotPath(accountID, buildID string) string {
	sum := sha256.Sum256([]byte(accountID + "|" + buildID))
	return filepath.Join(a.skinSnapshotsDir(), hex.EncodeToString(sum[:8])+".json")
}

func (a *App) saveSkinSnapshot(snap buildSkinSnapshot) error {
	if err := os.MkdirAll(a.skinSnapshotsDir(), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(a.skinSnapshotPath(snap.AccountID, snap.BuildID), snap)
}

func (a *App) loadSkinSnapshot(accountID, buildID string) (*buildSkinSnapshot, error) {
	data, err := os.ReadFile(a.skinSnapshotPath(accountID, buildID))
	if err != nil {
		return nil, err
	}
	var snap buildSkinSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (a *App) deleteSkinSnapshot(accountID, buildID string) {
	_ = os.Remove(a.skinSnapshotPath(accountID, buildID))
}

// skinRestoreEnabled — чи треба повертати попередній вигляд після зупинки цієї збірки.
func skinRestoreEnabled(icfg model.InstanceConfig) bool {
	return icfg.SkinRestoreOnExit == nil || *icfg.SkinRestoreOnExit
}

// applyBuildSkinBeforeLaunch застосовує пресет «Скіна збірки» на акаунт перед стартом гри.
func (a *App) applyBuildSkinBeforeLaunch(buildID string, account model.Account, icfg model.InstanceConfig) error {
	if icfg.SkinPresetID == "" {
		return nil
	}
	licensed := account.IsLicensed || account.Type == "microsoft"

	var (
		skinPNG       []byte
		slim, hasCape bool
		capeID        string
		err           error
	)
	if licensed {
		skinPNG, slim, capeID, hasCape, err = a.wardrobe.SnapshotActiveLook(account.ID)
	} else {
		var found bool
		skinPNG, slim, found, err = a.fetchSkinServerLook(account.Username)
		if !found {
			skinPNG = nil
		}
	}
	if err != nil {
		return fmt.Errorf("скіна збірки: не вдалося зняти снапшот поточного вигляду: %w", err)
	}
	snap := buildSkinSnapshot{
		AccountID: account.ID,
		BuildID:   buildID,
		PresetID:  icfg.SkinPresetID,
		SkinPNG:   base64.StdEncoding.EncodeToString(skinPNG),
		Slim:      slim,
		CapeID:    capeID,
		HasCape:   hasCape,
		CreatedAt: time.Now().Unix(),

		ShaurmaSkin: !licensed,
	}
	preset, hasPreset := a.presetByID(account.Username, icfg.SkinPresetID)
	if hasPreset && preset.CapeSystem != "" {
		if st, err := a.GetShaurmaCapesFor(account.ID); err == nil {
			snap.HasShaurmaCape, snap.ShaurmaSource, snap.ShaurmaCapeID = true, st.Source, st.Active
		}
	}
	if err := a.saveSkinSnapshot(snap); err != nil {
		return fmt.Errorf("скіна збірки: не вдалося зберегти снапшот: %w", err)
	}
	a.skinRestoreTracker.clear(account.ID, buildID)
	defer a.forgetMojangLook(account.ID)

	if err := withSkinRetries(4, 2*time.Second, func() error {
		if !licensed {
			_, err := a.applyPresetToSkinServer(account.ID, icfg.SkinPresetID)
			return err
		}
		return a.wardrobe.ApplyPreset(account.ID, icfg.SkinPresetID)
	}); err != nil {
		return fmt.Errorf("скіна збірки: не вдалося застосувати пресет: %w", err)
	}
	if hasPreset && preset.CapeSystem != "" {
		if err := a.applyPresetCape(account.ID, preset); err != nil {
			return fmt.Errorf("скіна збірки: плащ не збережено на сервері Шаурми: %w", err)
		}
	}
	return nil
}

// presetByID — пресет гардероба акаунта за id.
func (a *App) presetByID(username, presetID string) (model.SkinPreset, bool) {
	for _, p := range a.wardrobe.ListPresets(username) {
		if p.ID == presetID {
			return p, true
		}
	}
	return model.SkinPreset{}, false
}

// restoreBuildSkinAfterExit повертає акаунту попередній скін і плащ після зупинки збірки.
func (a *App) restoreBuildSkinAfterExit(buildID, accountID string) {
	snap, err := a.loadSkinSnapshot(accountID, buildID)
	if err != nil {
		return
	}

	icfg := a.cfg.GetInstanceConfig(buildID)
	if !skinRestoreEnabled(icfg) {
		a.deleteSkinSnapshot(accountID, buildID)
		a.skinRestoreTracker.clear(buildID, accountID)
		return
	}

	a.emitSkinRestore(SkinRestoreStatus{
		BuildID: buildID, AccountID: accountID,
		Status: "restoring", Attempt: 1, MaxAttempts: 6, RestoreOnExit: true,
	})

	defer a.forgetMojangLook(accountID)
	skinPNG, _ := base64.StdEncoding.DecodeString(snap.SkinPNG)
	const maxAttempts = 6
	attempt := 0
	err = withSkinRetries(maxAttempts, 3*time.Second, func() error {
		attempt++
		if a.sessionsM.IsRunning(accountID, buildID) {
			return errSessionRestarted
		}
		a.emitSkinRestore(SkinRestoreStatus{
			BuildID: buildID, AccountID: accountID,
			Status: "restoring", Attempt: attempt, MaxAttempts: maxAttempts, RestoreOnExit: true,
		})
		if snap.ShaurmaSkin {
			if len(skinPNG) > 0 {
				model := "classic"
				if snap.Slim {
					model = "slim"
				}
				if err := a.uploadSkinFor(accountID, base64.StdEncoding.EncodeToString(skinPNG), model); err != nil {
					return err
				}
			}
		} else if err := a.wardrobe.RestoreLook(accountID, skinPNG, snap.Slim, snap.CapeID, snap.HasCape); err != nil {
			return err
		}
		if snap.HasShaurmaCape {
			return a.SelectShaurmaCapeFor(accountID, snap.ShaurmaSource, snap.ShaurmaCapeID)
		}
		return nil
	})
	if err == errSessionRestarted {
		a.skinRestoreTracker.clear(buildID, accountID)
		return
	}
	if err != nil {
		if buf := a.consoleBufFor(accountID, buildID); buf != nil {
			buf.AppendLevel(console.LevelWarn, fmt.Sprintf("Не вдалося повернути попередній скін: %v (повториться при наступному запуску лаунчера)", err))
		}
		a.emitSkinRestore(SkinRestoreStatus{
			BuildID: buildID, AccountID: accountID,
			Status: "failed", Attempt: maxAttempts, MaxAttempts: maxAttempts,
			Error: err.Error(), RestoreOnExit: true,
		})
		return
	}
	a.deleteSkinSnapshot(accountID, buildID)
	a.skinRestoreTracker.clear(buildID, accountID)
	a.emitSkinRestore(SkinRestoreStatus{
		BuildID: buildID, AccountID: accountID,
		Status: "done", Attempt: 0, MaxAttempts: maxAttempts, RestoreOnExit: true,
	})
}

// restoreStaleBuildSkins викликається при старті лаунчера (після restoreRunningGame).
func (a *App) restoreStaleBuildSkins() {
	entries, err := os.ReadDir(a.skinSnapshotsDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.skinSnapshotsDir(), e.Name()))
		if err != nil {
			continue
		}
		var snap buildSkinSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			continue
		}
		if a.sessionsM.IsRunning(snap.AccountID, snap.BuildID) {
			continue
		}
		if _, ok := a.cfg.GetAccountByID(snap.AccountID); !ok {
			a.deleteSkinSnapshot(snap.AccountID, snap.BuildID)
			continue
		}
		a.restoreBuildSkinAfterExit(snap.BuildID, snap.AccountID)
	}
}

// errSessionRestarted — сигнальна помилка для restore.
var errSessionRestarted = fmt.Errorf("build skin: session restarted")

// SkinRestoreStatus — стан повернення скіна для конкретної (акаунт, збірка).
type SkinRestoreStatus struct {
	BuildID       string `json:"buildId"`
	AccountID     string `json:"accountId"`
	Status        string `json:"status"`
	Attempt       int    `json:"attempt"`
	MaxAttempts   int    `json:"maxAttempts"`
	Error         string `json:"error,omitempty"`
	RestoreOnExit bool   `json:"restoreOnExit"`
}

// skinRestoreTracker тримає поточний стан повернень у пам'яті.
type skinRestoreTracker struct {
	mu sync.Mutex
	on map[string]SkinRestoreStatus
}

func newSkinRestoreTracker() *skinRestoreTracker {
	return &skinRestoreTracker{on: map[string]SkinRestoreStatus{}}
}

func (t *skinRestoreTracker) key(buildID, accountID string) string {
	return buildID + "|" + accountID
}

func (t *skinRestoreTracker) set(s SkinRestoreStatus) {
	t.mu.Lock()
	t.on[t.key(s.BuildID, s.AccountID)] = s
	t.mu.Unlock()
}

// emitSkinRestore — оновлює трекер і шле подію skin:restore на фронтенд.
func (a *App) emitSkinRestore(s SkinRestoreStatus) {
	a.skinRestoreTracker.set(s)
	a.emit("skin:restore", s)
}

func (t *skinRestoreTracker) clear(buildID, accountID string) {
	t.mu.Lock()
	delete(t.on, t.key(buildID, accountID))
	t.mu.Unlock()
}

func (t *skinRestoreTracker) get(buildID, accountID string) (SkinRestoreStatus, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.on[t.key(buildID, accountID)]
	return s, ok
}

// GetBuildSkinRestoreStatus повертає стан повернення скіна для збірки (для панелі в розділі «Гра»).
func (a *App) GetBuildSkinRestoreStatus(buildID, accountID string) SkinRestoreStatus {
	icfg := a.cfg.GetInstanceConfig(buildID)
	restoreOn := skinRestoreEnabled(icfg)

	if s, ok := a.skinRestoreTracker.get(buildID, accountID); ok {
		s.RestoreOnExit = restoreOn
		return s
	}

	if _, err := a.loadSkinSnapshot(accountID, buildID); err == nil {
		if a.sessionsM.IsRunning(accountID, buildID) {
			return SkinRestoreStatus{Status: "applied", RestoreOnExit: restoreOn}
		}
		return SkinRestoreStatus{Status: "pending", RestoreOnExit: restoreOn}
	}

	return SkinRestoreStatus{Status: "none", RestoreOnExit: restoreOn}
}

// withSkinRetries повторює операцію з бек-офом: 1-ша спроба одразу, далі base*2^n.
func withSkinRetries(attempts int, base time.Duration, fn func() error) error {
	var err error
	for i := 0; i < attempts; i++ {
		if err = fn(); err == nil {
			return nil
		}
		if i < attempts-1 {
			time.Sleep(base * time.Duration(1<<uint(i)))
		}
	}
	return err
}
