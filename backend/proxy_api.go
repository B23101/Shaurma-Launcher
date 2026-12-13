package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/netproxy"
)

func proxyConfigOf(s model.Settings) netproxy.Config {
	return netproxy.Config{
		Mode: s.ProxyMode, Host: s.ProxyHost, Port: s.ProxyPort,
		User: s.ProxyUser, Password: s.ProxyPassword,
	}
}

// applyProxy застосовує налаштування проксі до всіх HTTP-клієнтів лаунчера.
func (a *App) applyProxy() {
	s := a.cfg.GetSettings()
	netproxy.Set(proxyConfigOf(s))
	netproxy.SetResponseTimeout(time.Duration(s.HTTPTimeoutSec) * time.Second)
}

// TestProxyConnection перевіряє, чи лаунчер дістається до інтернету з поточними налаштуваннями проксі.
// Порожній рядок — усе гаразд, інакше текст помилки.
func (a *App) TestProxyConnection() string {
	if err := netproxy.Validate(proxyConfigOf(a.cfg.GetSettings())); err != nil {
		return err.Error()
	}
	a.applyProxy()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://api.modrinth.com/", nil)
	if err != nil {
		return err.Error()
	}
	client := &http.Client{Transport: &http.Transport{Proxy: netproxy.Func}}
	resp, err := client.Do(req)
	if err != nil {
		return err.Error()
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusProxyAuthRequired {
		return "проксі вимагає логін і пароль"
	}
	if resp.StatusCode >= 500 {
		return fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return ""
}
