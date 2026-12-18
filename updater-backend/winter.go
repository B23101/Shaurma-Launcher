package main

import (
	"encoding/json"
	"fmt"
	"time"

	"shrm-updater-backend/internal/prefs"
)

// winterActive — чи триває зимове оформлення за налаштуваннями лаунчера.
// Та сама логіка, що в backend/internal/season (окремий модуль, тож копія).
func winterActive(installDir string, now time.Time) bool {
	s := struct {
		Enabled *bool  `json:"winterMode"`
		Start   string `json:"winterStart"`
		End     string `json:"winterEnd"`
	}{}
	if raw, ok := prefs.Raw(installDir); ok {
		_ = json.Unmarshal([]byte(raw), &s)
	}
	if s.Enabled != nil && !*s.Enabled {
		return false
	}
	return inSeason(s.Start, s.End, now)
}

// inSeason — чи входить now у проміжок «ММ-ДД»; проміжок може переходити через Новий рік.
func inSeason(start, end string, now time.Time) bool {
	valid := func(md string) bool {
		_, err := time.Parse("2006-01-02", "2000-"+md)
		return err == nil
	}
	if !valid(start) {
		start = "12-10"
	}
	if !valid(end) {
		end = "01-07"
	}
	today := fmt.Sprintf("%02d-%02d", now.Month(), now.Day())
	if start <= end {
		return today >= start && today <= end
	}
	return today >= start || today <= end
}
