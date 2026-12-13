module shaurma-shell

go 1.25.0

require github.com/wailsapp/wails/v3 v3.0.0-alpha2.121

require (
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/coder/websocket v1.8.14 // indirect
	github.com/go-ole/go-ole v1.3.0
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	golang.org/x/sys v0.47.0
)

require shaurma-trust v0.0.0-00010101000000-000000000000

replace shaurma-trust => ../updater-backend/trust

require shaurma-gameprocess v0.0.0

replace shaurma-gameprocess => ../backend/gameprocess
