package main

import "testing"

func TestJarStem(t *testing.T) {
	for name, want := range map[string]string{
		"LuckPerms-Bukkit-5.4.102.jar":         "luckperms",
		"FastAsyncWorldEdit-Paper-2.16.3.jar":  "fastasyncworldedit",
		"FastAsyncWorldEdit-Bukkit-2.13.0.jar": "fastasyncworldedit",
		"EssentialsX-2.21.0.jar":               "essentialsx",
		"EssentialsXChat-2.21.0.jar":           "essentialsxchat",
		"lithium-fabric-0.15.0+mc1.21.1.jar":   "lithium",
		"ViaVersion-5.13.2.jar.disabled":       "viaversion",
		"Geyser-Velocity.jar":                  "geyser",
		"fabric-api-0.116.0+1.21.1.jar":        "fabric-api",
		"create-1.21.1-6.0.6.jar":              "create",
	} {
		if got := jarStem(name); got != want {
			t.Errorf("jarStem(%q) = %q, очікували %q", name, got, want)
		}
	}
}

func TestCanCheckUpdates(t *testing.T) {
	for _, c := range []struct {
		mc, loader string
		want       bool
	}{{"1.21.1", "paper", true}, {"", "velocity", true}, {"", "paper", false}, {"1.21.1", "", false}} {
		if got := canCheckUpdates(c.mc, c.loader); got != c.want {
			t.Errorf("canCheckUpdates(%q, %q) = %v", c.mc, c.loader, got)
		}
	}
}
