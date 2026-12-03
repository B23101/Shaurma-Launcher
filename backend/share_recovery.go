// Поділитися збіркою / сервером (фаза J плану): повне копіювання друзям через P2P.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/share"
	"time"
)

// shareBoot — один раз за запуск.
func (a *App) shareBoot() {
	shareBootOnce.Do(func() {
		inDir := filepath.Join(a.shareRoot(), "in")
		entries, _ := os.ReadDir(inDir)
		for _, e := range entries {
			stage := filepath.Join(inDir, e.Name())
			if !e.IsDir() || !shareKeyRe.MatchString(e.Name()) {
				_ = safedel.RemoveAll(stage)
				continue
			}
			if _, done, err := share.RecoverInstall(stage, a.shareInstallRegistered); err == nil && done {
				_ = safedel.RemoveAll(stage)
				continue
			}
			st, err := os.Stat(filepath.Join(stage, "card.json"))
			if err != nil || time.Since(st.ModTime()) > shareStageMaxAge {
				_ = safedel.RemoveAll(stage)
			}
		}
		h := a.shareHist()
		for _, raw := range h.List("in") {
			var v ShareInView
			if json.Unmarshal(raw, &v) == nil && shareInActive(v.Phase) {
				v.Phase, v.Reason, v.UpdatedAt = "cancelled", share.ReasonInterrupted, nowMs()
				v.Progress.SpeedBPS, v.Progress.Reconnecting = 0, false
				_ = h.Put("in", v.ID, v)
			}
		}
		for _, raw := range h.List("out") {
			var v ShareOutView
			if json.Unmarshal(raw, &v) != nil || (v.Phase != "preparing" && v.Phase != "ready") {
				continue
			}
			v.Phase, v.Reason, v.UpdatedAt = "closed", share.ReasonInterrupted, nowMs()
			for i := range v.Recipients {
				r := &v.Recipients[i]
				if share.IsFinalState(r.State) {
					continue
				}
				r.State, r.Reason, r.Offline, r.SpeedBPS = share.StateRevoked, share.ReasonInterrupted, false, 0
				a.shareSendControl(r.ID, share.Control{SID: v.ID, Event: share.CtlCancelled, Reason: share.ReasonSenderOffline, Name: v.Name},
					shareCtlHuman(share.CtlCancelled, share.ReasonSenderOffline, v.Name))
			}
			_ = h.Put("out", v.ID, v)
		}
	})
}

// ShareRecoverable — недокачані прийоми з попереднього сеансу (після краху/закриття).
type ShareRecoverable struct {
	MID       string `json:"mid"`
	Name      string `json:"name"`
	From      string `json:"from"`
	FilesDone int    `json:"filesDone"`
	Files     int    `json:"files"`
	Bytes     int64  `json:"bytes"`
	Kind      string `json:"kind"`
	Complete  bool   `json:"complete"`
	Reason    string `json:"reason,omitempty"`
	Card      string `json:"card"`
}

func (a *App) ListShareRecoverable() []ShareRecoverable {
	a.shareBoot()
	entries, err := os.ReadDir(filepath.Join(a.shareRoot(), "in"))
	if err != nil {
		return nil
	}
	var out []ShareRecoverable
	for _, e := range entries {
		if !e.IsDir() || !shareKeyRe.MatchString(e.Name()) {
			continue
		}
		stage := filepath.Join(a.shareRoot(), "in", e.Name())
		raw, err := os.ReadFile(filepath.Join(stage, "card.json"))
		if err != nil {
			continue
		}
		var cj struct {
			Card string `json:"card"`
			From string `json:"from"`
		}
		if json.Unmarshal(raw, &cj) != nil {
			continue
		}
		card, err := parseShareCard(cj.Card)
		if err != nil {
			continue
		}
		if in := a.getShareIn(card.SID); in != nil {
			in.mu.Lock()
			p := in.view.Phase
			in.mu.Unlock()
			if shareInActive(p) || p == "done" {
				continue
			}
		}
		info, _ := share.ReadStage(stage)
		r := ShareRecoverable{MID: card.MID, Name: card.Name, From: cj.From, FilesDone: info.FilesDone, Files: card.Files,
			Bytes: card.Bytes, Kind: card.Kind, Complete: info.Complete && info.ManifestID == card.MID, Card: cj.Card}
		var hv ShareInView
		if a.shareHist().Get("in", card.SID, &hv) {
			r.Reason = hv.Reason
		}
		out = append(out, r)
	}
	return out
}

// ShareResumeRecovered — продовжити недокачане (з картки, збереженої при старті прийому).
func (a *App) ShareResumeRecovered(mid string) (ShareInView, error) {
	if !shareKeyRe.MatchString(mid) {
		return ShareInView{}, errors.New("некоректний ідентифікатор")
	}
	raw, err := os.ReadFile(filepath.Join(a.shareStageDir(mid), "card.json"))
	if err != nil {
		return ShareInView{}, errors.New("дані передачі не знайдено")
	}
	var cj struct {
		Card        string `json:"card"`
		From        string `json:"from"`
		FromAccount string `json:"fromAccount"`
	}
	if err := json.Unmarshal(raw, &cj); err != nil {
		return ShareInView{}, err
	}
	return a.ShareAccept(cj.Card, cj.FromAccount, cj.From)
}

// ShareDiscardRecovered — стерти недокачане з попереднього сеансу.
func (a *App) ShareDiscardRecovered(mid string) error {
	if !shareKeyRe.MatchString(mid) {
		return errors.New("некоректний ідентифікатор")
	}
	return safedel.RemoveAll(a.shareStageDir(mid))
}
