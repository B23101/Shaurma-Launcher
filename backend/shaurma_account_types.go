package main

// ShaurmaAccountInfo — що UI знає про акаунт Шаурми активного акаунта лаунчера.
type ShaurmaAccountInfo struct {
	HasAccount        bool   `json:"hasAccount"`
	AccountID         string `json:"accountId,omitempty"`
	Nickname          string `json:"nickname,omitempty"`
	LauncherAccountID string `json:"launcherAccountId,omitempty"`
	LauncherNick      string `json:"launcherNick,omitempty"`
	IsLicensed        bool   `json:"isLicensed"`
	Type              string `json:"type,omitempty"`
	UUID              string `json:"uuid,omitempty"`
	CreatedAt         int64  `json:"createdAt,omitempty"`
	NickLocked        bool   `json:"nickLocked"`
	CanUpgrade        bool   `json:"canUpgrade"`
	Reason            string `json:"reason,omitempty"`
}

// ShaurmaProfile — повний профіль акаунта Шаурми для окремої сторінки «Акаунт» у налаштуваннях.
type ShaurmaProfile struct {
	HasAccount bool   `json:"hasAccount"`
	AccountID  string `json:"accountId,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
	Type       string `json:"type,omitempty"`
	Licensed   bool   `json:"licensed"`
	UUID       string `json:"uuid,omitempty"`
	CreatedAt  int64  `json:"createdAt,omitempty"`

	NickLocked      bool  `json:"nickLocked"`
	NickChangesLeft int   `json:"nickChangesLeft"`
	NickResetAt     int64 `json:"nickResetAt,omitempty"`

	Handle             string `json:"handle,omitempty"`
	HandleNextChangeAt int64  `json:"handleNextChangeAt,omitempty"`

	Bio   string `json:"bio,omitempty"`
	Color string `json:"color,omitempty"`

	LauncherAccountID string `json:"launcherAccountId,omitempty"`
	LauncherNick      string `json:"launcherNick,omitempty"`
	CanUpgrade        bool   `json:"canUpgrade"`

	GameSeconds int64 `json:"gameSeconds"`
	BuildsCount int   `json:"buildsCount"`
	Friends     int   `json:"friends"`

	Reason string `json:"reason,omitempty"`
}

// SignInResult — підсумок кроку входу (Google / Microsoft) для UI.
type SignInResult struct {
	Status     string         `json:"status"`
	Provider   string         `json:"provider"`
	Nickname   string         `json:"nickname,omitempty"`
	Licensed   bool           `json:"licensed"`
	Existing   bool           `json:"existing"`
	NoLicense  string         `json:"noLicense,omitempty"`
	Devices    []DeviceChoice `json:"devices,omitempty"`
	MaxDevices int            `json:"maxDevices,omitempty"`
}

// DeviceChoice — пристрій у списку «кого вилучити» при досягнутому ліміті.
type DeviceChoice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ClientName string `json:"clientName"`
	OS         string `json:"os"`
	LastSeenAt int64  `json:"lastSeenAt"`
	Country    string `json:"country"`
}

// NickCheckResult — відповідь «чи можна взяти цей нік».
type NickCheckResult struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Message   string `json:"message,omitempty"`
}
