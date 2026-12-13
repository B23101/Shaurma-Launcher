package main

import (
	"context"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/netstate"
	"time"
)

const (
	networkStatusInterval = 20 * time.Second
	// networkRecheckInterval — після невдалої перевірки дивимось швидше, щоб не тримати хибний «офлайн».
	networkRecheckInterval = 5 * time.Second
	networkCheckTimeout    = 5 * time.Second
)

// checkNetwork опитує кілька незалежних сайтів і каже, чи інтернет є: достатньо відповіді від будь-якого.
func checkNetwork() bool {
	return netstate.Online(context.Background(), netstate.DefaultProbes, networkCheckTimeout)
}

// startNetworkStatusLoop запускає фоновий пінгер.
func (a *App) startNetworkStatusLoop() {
	go func() {
		defer crashguard.Recover("startNetworkStatusLoop")
		tr := &netstate.Tracker{}
		for {
			online := checkNetwork()
			if state, changed := tr.Update(online); changed {
				a.emit("network:status", map[string]bool{"online": state})
			}
			wait := networkStatusInterval
			if !online {
				wait = networkRecheckInterval
			}
			time.Sleep(wait)
		}
	}()
}

// CheckNetwork — одноразова перевірка стану мережі на вимогу.
func (a *App) CheckNetwork() bool {
	return checkNetwork()
}
