package main

// SetPresenceMode — mode: "online" | "away" | "dnd" | "invisible".
func (a *App) SetPresenceMode(mode string) string {
	s := a.cfg.GetSettings()
	pm := ""
	dnd := false
	switch mode {
	case "away":
		pm = "away"
	case "invisible":
		pm = "invisible"
	case "dnd":
		dnd = true
	default:
		mode = "online"
	}
	s.PresenceMode = pm
	s.NotifyDnd = dnd
	_ = a.cfg.UpdateSettings(s)
	a.taskbarBadgeRefresh()
	if svc := currentSocialService(); svc != nil {
		if dnd {
			svc.SetManualPresence("dnd")
		} else {
			svc.SetManualPresence(pm)
		}
	}
	return mode
}
