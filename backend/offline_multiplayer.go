package main

import (
	"strings"

	"shaurma-launcher-backend/internal/model"
)

// offlineMultiplayerJVMArgs — для запуску без authlib-injector: 1.16.4/1.16.5 самі питають
// у Mojang права акаунта й можуть вимкнути мережу офлайн-гравцю. З недосяжними адресами
// API гра лишає мультиплеєр увімкненим. З інжектором це робить локальний проксі скінів.
func offlineMultiplayerJVMArgs(account model.Account, mcVersion string, jvmArgs []string) []string {
	if mcVersion != "1.16.4" && mcVersion != "1.16.5" || !tokenlessOfflineSkinAccount(account) {
		return nil
	}
	for _, arg := range jvmArgs {
		if strings.HasPrefix(arg, "-javaagent:") && strings.Contains(arg, authlibInjectorJarName) {
			return nil
		}
	}
	const host = "=https://nope.invalid"
	return []string{
		"-Dminecraft.api.auth.host" + host,
		"-Dminecraft.api.account.host" + host,
		"-Dminecraft.api.session.host" + host,
		"-Dminecraft.api.services.host" + host,
	}
}
