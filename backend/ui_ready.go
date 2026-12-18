package main

import "time"

// ui_ready.go — сигнал «фронтенд змонтовано, можна показувати вікно».
func (a *App) UIReady() {
	a.notifyRestartedAfterCrash()
	a.applyWinterLook()
	if consumeBackgroundStart() {
		a.ensureTray()
		if shortcutColdStart.Load() {
			a.shortcutSafetyNet()
		}
		time.AfterFunc(backgroundTrimDelay, trimNowForHiddenWindow)
		return
	}
	bridgeWindowOp("main", "show")
}

// backgroundTrimDelay — скільки чекати після монтування UI перед першим тримом у фоновому старті.
const backgroundTrimDelay = 45 * time.Second
