package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"shaurma-launcher-backend/internal/imagemime"
	"shaurma-launcher-backend/internal/localhttp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const modIconRoutePrefix = "/modicon/"

var modIconSrv struct {
	once  sync.Once
	base  string
	token string
	port  int
	srv   *http.Server
}

// GetModIconBase повертає базовий URL локального сервера іконок.
func (a *App) GetModIconBase() string {
	modIconSrv.once.Do(func() { a.startModIconServer() })
	return modIconSrv.base
}

func (a *App) startModIconServer() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		_ = ln.Close()
		return
	}
	token := hex.EncodeToString(raw)
	port := ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc(modIconRoutePrefix, func(w http.ResponseWriter, r *http.Request) {
		a.serveModIcon(w, r, token, port)
	})
	mux.HandleFunc(packIconRoutePrefix, func(w http.ResponseWriter, r *http.Request) {
		a.servePackIcon(w, r, token, port)
	})
	mux.HandleFunc(worldMapRoute, func(w http.ResponseWriter, r *http.Request) {
		a.serveWorldMap(w, r, token, port)
	})
	mux.HandleFunc(mascotRoute, func(w http.ResponseWriter, r *http.Request) {
		a.serveMascot(w, r, token, port)
	})
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	modIconSrv.srv = srv
	modIconSrv.token = token
	modIconSrv.port = port
	modIconSrv.base = fmt.Sprintf("http://127.0.0.1:%d%s%s", port, modIconRoutePrefix, token)
	go func() { _ = srv.Serve(ln) }()
}

// stopModIconServer закриває сервер при вимкненні бекенду (безпечно, якщо він так і не стартував).
func stopModIconServer() {
	if modIconSrv.srv != nil {
		_ = modIconSrv.srv.Close()
	}
}

func (a *App) serveModIcon(w http.ResponseWriter, r *http.Request, token string, port int) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !localhttp.HostAllowed(r.Host, port) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, modIconRoutePrefix)
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) != 3 {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(parts[0]), []byte(token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	packID, fileName := parts[1], parts[2]
	for _, s := range []string{packID, fileName} {
		if s == "" || s == "." || s == ".." || s != filepath.Base(s) || strings.ContainsAny(s, `\/`) {
			http.NotFound(w, r)
			return
		}
	}

	jar := a.modMgr.ResolveJarPath(a.instanceModsDir(packID), fileName)
	if jar == "" {
		http.NotFound(w, r)
		return
	}
	dataURL := a.modMgr.IconDataOf(jar)
	mime, body, ok := imagemime.ParseDataURL(dataURL)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mime)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}
