package main

import (
	"fmt"

	"shaurma-gameprocess/sandbox"
)

// SetPackSandbox вмикає чи вимикає пісочницю для однієї збірки ("" — як у налаштуваннях лаунчера).
func (a *App) SetPackSandbox(packID, mode string) error {
	switch mode {
	case "", "never", "unknown", "always":
	default:
		return fmt.Errorf("невідомий режим пісочниці: %s", mode)
	}
	c := a.cfg.GetInstanceConfig(packID)
	c.ID = packID
	c.SandboxModeOverride = mode
	if err := a.cfg.SaveInstanceConfig(c); err != nil {
		return err
	}
	a.emit("sandbox:changed", packID)
	return nil
}

// PackSandboxState — що показувати на позначці пісочниці.
type PackSandboxState struct {
	// On — наступний запуск буде ізольованим, Running — гра вже працює в пісочниці.
	On      bool   `json:"on"`
	Running bool   `json:"running"`
	Reason  string `json:"reason,omitempty"`
	Network bool   `json:"network"`
}

// GetPackSandbox — чи ізольована гра цієї збірки й чому.
func (a *App) GetPackSandbox(packID string) PackSandboxState {
	c := a.launchConfig(packID, nil)
	st := PackSandboxState{Network: a.cfg.GetSettings().SandboxNetwork}
	if c.SandboxNetworkOverride != nil {
		st.Network = *c.SandboxNetworkOverride
	}
	st.On, st.Reason = a.sandboxWanted(packID, c)
	_, st.Running = sandboxRunning.Load(packID)
	return st
}

// PickSandboxFolder відкриває вибір теки, до якої моди в пісочниці матимуть доступ ("" — вибір скасовано).
func (a *App) PickSandboxFolder() (string, error) {
	dir := bridgeDialogOpenFile("Тека, доступна модам у пісочниці", true, nil)
	if dir == "" {
		return "", nil
	}
	if err := sandbox.CheckFolder(dir, a.sandboxPrivateDirs()); err != nil {
		return "", err
	}
	return dir, nil
}
