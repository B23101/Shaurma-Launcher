package main

import (
	"sync"

	"shaurma-launcher-backend/internal/social"
)

// BlockAccount — заблокувати акаунт: дружба розривається, нові запити та повідомлення між вами заборонені.
func (a *App) BlockAccount(accountID string) error {
	return a.socialService().Block(accountID)
}

// UnblockAccount — зняти блокування (дружба не повертається сама).
func (a *App) UnblockAccount(accountID string) error {
	return a.socialService().Unblock(accountID)
}

// GetBlockedAccounts — список заблокованих мною акаунтів.
func (a *App) GetBlockedAccounts() ([]social.BlockedAccount, error) {
	return a.socialService().Blocks()
}

// GetChatPeerProfile — нік і @handle співрозмовника, який не є другом.
func (a *App) GetChatPeerProfile(accountID string) (social.PeerProfile, error) {
	return a.socialService().PeerProfile(accountID)
}

// strangerNicks — кеш ніків не-друзів для тостів (accountId → нік).
var strangerNicks sync.Map

// strangerNickname повертає нік співрозмовника, що не є другом ("" — невідомо).
func (a *App) strangerNickname(accountID string) string {
	if v, ok := strangerNicks.Load(accountID); ok {
		return v.(string)
	}
	svc := currentSocialService()
	if svc == nil {
		return ""
	}
	p, err := svc.PeerProfile(accountID)
	if err != nil {
		return ""
	}
	nick := cleanNotifyText(p.Nickname)
	if nick != "" {
		strangerNicks.Store(accountID, nick)
	}
	return nick
}

// SearchFriendCandidates — підказки для поля «Додати друга» (нік або @handle, від 2 символів).
func (a *App) SearchFriendCandidates(query string) ([]social.UserHit, error) {
	a.startSocialIfLoggedIn()
	return a.socialService().SearchUsers(query)
}

// GetFriendProfile — профіль друга для вікна «Профіль».
func (a *App) GetFriendProfile(accountID string) (social.FriendProfile, error) {
	return a.socialService().FriendProfile(accountID)
}

// GetProfileVisibility — кому я показую свій профіль: "friends" | "nobody".
func (a *App) GetProfileVisibility() (string, error) {
	return a.socialService().ProfileVisibility()
}

// SetProfileVisibility — змінити, кому я показую свій профіль ("friends" | "nobody").
func (a *App) SetProfileVisibility(v string) error {
	return a.socialService().SetProfileVisibility(v)
}

// GetMutualVisibility — кому я показую імена спільних друзів і назви спільних груп.
func (a *App) GetMutualVisibility() (string, error) {
	return a.socialService().MutualVisibility()
}

// SetMutualVisibility — змінити, кому я показую спільних друзів і групи.
func (a *App) SetMutualVisibility(v string) error {
	return a.socialService().SetMutualVisibility(v)
}
