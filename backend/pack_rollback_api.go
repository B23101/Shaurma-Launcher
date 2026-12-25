package main

import "shaurma-launcher-backend/internal/custompack"

// GetPackRollback — попередня версія модпака, на яку можна повернутись (nil — немає).
func (a *App) GetPackRollback(packID string) *custompack.Rollback {
	if _, ok := a.customPacks.Get(packID); !ok {
		return nil
	}
	return custompack.GetRollback(a.cfg.InstancesDir(), packID)
}

// RollbackPackUpdate повертає модпак на версію перед останнім оновленням.
func (a *App) RollbackPackUpdate(packID string) (custompack.Pack, error) {
	if err := a.modsBusyErr(packID); err != nil {
		return custompack.Pack{}, err
	}
	if err := a.errPackRunning(packID); err != nil {
		return custompack.Pack{}, err
	}
	p, err := custompack.RollbackUpdate(a.customPacks, a.cfg.InstancesDir(), packID)
	if err == nil {
		a.emit("builds:changed", packID)
	}
	return p, err
}
