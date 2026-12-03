package main

import (
	"strings"

	"shaurma-launcher-backend/internal/model"
)

// chatMuteState — поточний список мутнутих діалогів + два перемикачі.
type chatMuteState struct {
	All       bool     `json:"all"`
	Sound     bool     `json:"sound"`
	MutedList []string `json:"muted"`
}

// GetChatMuteState повертає три рівні муту чатів (settings.json).
func (a *App) GetChatMuteState() chatMuteState {
	s := a.cfg.GetSettings()
	out := chatMuteState{All: s.ChatMuteAll, Sound: s.ChatMuteSound, MutedList: s.MutedChats}
	if out.MutedList == nil {
		out.MutedList = []string{}
	}
	return out
}

// isChatMutedAccount — мут за accountId зі списку (без DND/ChatMuteAll: ті вище в IsChatMuted).
func isChatMutedAccount(s model.Settings, accountID string) bool {
	for _, id := range s.MutedChats {
		if strings.EqualFold(id, accountID) {
			return true
		}
	}
	return false
}

// SetChatMuteAll — загальний мут чатів.
func (a *App) SetChatMuteAll(on bool) chatMuteState {
	s := a.cfg.GetSettings()
	s.ChatMuteAll = on
	_ = a.cfg.UpdateSettings(s)
	a.taskbarBadgeRefresh()
	return a.GetChatMuteState()
}

// SetChatMuteSound — мут звуку сповіщень чату.
func (a *App) SetChatMuteSound(on bool) chatMuteState {
	s := a.cfg.GetSettings()
	s.ChatMuteSound = on
	_ = a.cfg.UpdateSettings(s)
	return a.GetChatMuteState()
}

// SetChatMuted — мут/розмут одного діалогу.
func (a *App) SetChatMuted(accountID string, muted bool) chatMuteState {
	if accountID == "" {
		return a.GetChatMuteState()
	}
	s := a.cfg.GetSettings()
	list := make([]string, 0, len(s.MutedChats)+1)
	for _, id := range s.MutedChats {
		if id != accountID {
			list = append(list, id)
		}
	}
	if muted {
		list = append(list, accountID)
	}
	s.MutedChats = list
	_ = a.cfg.UpdateSettings(s)
	a.taskbarBadgeRefresh()
	return a.GetChatMuteState()
}

// isChatMuted — чи сповіщення цього діалогу мають бути приглушені.
func (a *App) isChatMuted(accountID string) bool {
	s := a.cfg.GetSettings()
	if s.NotifyDnd {
		return true
	}
	if s.ChatMuteAll {
		return true
	}
	return isChatMutedAccount(s, accountID)
}
