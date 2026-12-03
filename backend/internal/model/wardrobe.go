package model

// SkinPreset — збережений пресет гардеробу (скін + опційний плащ).
type SkinPreset struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	SkinPath      string `json:"skinPath"`
	SlimArms      bool   `json:"slimArms"`
	CapePath      string `json:"capePath,omitempty"`
	CapeURL       string `json:"capeUrl,omitempty"`
	Source        string `json:"source"`
	SourceNick    string `json:"sourceNick,omitempty"`
	CapeSystem    string `json:"capeSystem,omitempty"`
	ShaurmaCapeID string `json:"shaurmaCapeId,omitempty"`
	CreatedAt     int64  `json:"createdAt"`
}

// CapeInfo — плащ.
type CapeInfo struct {
	ID     string `json:"id"`
	Alias  string `json:"alias"`
	URL    string `json:"url"`
	Active bool   `json:"active"`
}

// PlayerProfile — результат пошуку гравця за ніком (фіча "Скопіювати скін гравця").
type PlayerProfile struct {
	Nickname string `json:"nickname"`
	UUID     string `json:"uuid"`
	SlimArms bool   `json:"slimArms"`
	SkinURL  string `json:"skinUrl"`
	CapeURL  string `json:"capeUrl,omitempty"`
}

// ActiveLook — поточний вигляд ліцензійного акаунта на Mojang.
type ActiveLook struct {
	SkinDataURL string `json:"skinDataUrl"`
	CapeDataURL string `json:"capeDataUrl,omitempty"`
	SlimArms    bool   `json:"slimArms"`
}
