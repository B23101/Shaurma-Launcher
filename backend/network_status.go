package main

import (
	"net/http"
	"shaurma-launcher-backend/internal/crashguard"
	"time"
)

const (
	networkStatusInterval = 20 * time.Second
	networkCheckTimeout   = 4 * time.Second
	networkCheckURL       = "https://api.modrinth.com/v2"
)

// checkNetwork робить один легкий HEAD-запит і повертає, чи інтернет є.
func checkNetwork() bool {
	client := &http.Client{Timeout: networkCheckTimeout}
	req, err := http.NewRequest(http.MethodHead, networkCheckURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0 (+netcheck)")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}

// startNetworkStatusLoop запускає фоновий пінгер.
func (a *App) startNetworkStatusLoop() {
	go func() {
		defer crashguard.Recover("startNetworkStatusLoop")
		last := -1
		check := func() {
			online := checkNetwork()
			cur := 0
			if online {
				cur = 1
			}
			if cur != last {
				last = cur
				a.emit("network:status", map[string]bool{"online": online})
			}
		}
		check()
		ticker := time.NewTicker(networkStatusInterval)
		defer ticker.Stop()
		for range ticker.C {
			check()
		}
	}()
}

// CheckNetwork — одноразова перевірка стану мережі на вимогу.
func (a *App) CheckNetwork() bool {
	return checkNetwork()
}
