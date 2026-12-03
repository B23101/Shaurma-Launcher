package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// frontendRoot — тека, з якої обслуговується фронтенд (порожньо = немає).
func frontendRoot() string {
	dir := exeDir()
	if st, err := os.Stat(filepath.Join(dir, "frontend")); err == nil && st.IsDir() {
		return filepath.Join(dir, "frontend")
	}
	if st, err := os.Stat(filepath.Join(dir, "frontend", "dist")); err == nil && st.IsDir() {
		return filepath.Join(dir, "frontend", "dist")
	}
	return ""
}

const updaterSplashHTML = `<!doctype html>
<html lang="uk">
<head>
<meta charset="UTF-8">
<title>Shaurma Launcher — Оновлення</title>
<style>
  body { margin:0; background:#14181d; color:#e8e8e8; font-family:Segoe UI,Arial,sans-serif;
         display:flex; align-items:center; justify-content:center; height:100vh; overflow:hidden; }
  .box { text-align:center; padding:16px; width:100%; box-sizing:border-box; }
  .logo { font-size:22px; font-weight:700; margin-bottom:14px; letter-spacing:.5px; }
  .logo span { color:#ffa62b; }
  .status { font-size:13px; opacity:.85; margin-top:12px; min-height:18px; }
  .track { width:100%; height:8px; background:#ffffff14; border-radius:4px; margin-top:14px; overflow:hidden; }
  .bar { width:0%; height:100%; background:#ffa62b; border-radius:4px; transition:width .25s ease; }
  .pct { font-size:12px; opacity:.6; margin-top:6px; }
  .spin { width:22px; height:22px; border:3px solid #ffa62b33; border-top-color:#ffa62b;
          border-radius:50%; margin:0 auto; animation:s 1s linear infinite; }
  @keyframes s { to { transform:rotate(360deg); } }
  /* Правило «вікно неактивне → анімації на паузу»: коли splash-вікно
     поза фокусом (подія window:active:updater-splash від shell / fallback
     blur), спінер ставиться на паузу на поточному кадрі. */
  .spin.paused { animation-play-state: paused; }
  .hidden { display:none; }
</style>
</head>
<body>
  <div class="box">
    <div class="logo">Shaurma<span>Launcher</span></div>
    <div id="spin" class="spin"></div>
    <div class="status" id="st">Перевірка оновлень...</div>
    <div class="track"><div class="bar" id="bar"></div></div>
    <div class="pct" id="pct"></div>
  </div>
  <script>
    (function () {
      var st = document.getElementById('st');
      var bar = document.getElementById('bar');
      var pct = document.getElementById('pct');
      var spin = document.getElementById('spin');
      function setPct(p) {
        if (!bar) return;
        if (spin) spin.style.display = 'none';
        bar.style.width = Math.max(0, Math.min(100, p)) + '%';
        if (pct) pct.textContent = Math.round(p) + '%';
      }
      if (window.runtime && window.runtime.Events) {
        // Правило «вікно неактивне → анімації на паузу»: скопована подія
        // від shell (WM_ACTIVATE, window_exec.go шле window:active:<id> для
        // не-головних вікон). Fallback — blur/focus/visibilitychange на
        // випадок dev-режиму без нативного каналу.
        var setPaused = function (p) {
          if (spin) spin.classList.toggle('paused', !!p);
        };
        var onActive = function (active) { setPaused(!active); };
        if (window.runtime.Events.On) {
          window.runtime.Events.On('window:active:updater-splash', function (e) {
            if (e && e.data) onActive(e.data.active !== false);
          });
        }
        window.addEventListener('focus', function () { onActive(true); });
        window.addEventListener('blur', function () { onActive(false); });
        document.addEventListener('visibilitychange', function () {
          if (document.hidden) onActive(false); else onActive(true);
        });
        window.runtime.Events.On('updater:status', function (e) {
          var m = e.data && e.data.message;
          if (st && m) st.textContent = m;
          if (e.data && e.data.status === 'up_to_date') setPct(100);
          if (e.data && e.data.status === 'launching') setPct(100);
          if (e.data && e.data.status === 'installing') setPct(100);
        });
        window.runtime.Events.On('updater:progress', function (e) {
          var p = e.data;
          if (p && p.bytesTotal > 0) setPct(p.bytesDone / p.bytesTotal * 100);
        });
      }
    })();
  </script>
</body>
</html>`

// fatalErrorHTML — віртуальна сторінка помилки.
const fatalErrorHTML = `<!doctype html>
<html lang="uk">
<head>
<meta charset="UTF-8">
<title>Shaurma Launcher — помилка</title>
<style>
  body { margin:0; background:#14181d; color:#e8e8e8; font-family:Segoe UI,Arial,sans-serif;
         display:flex; align-items:center; justify-content:center; height:100vh; }
  .box { max-width:480px; text-align:center; padding:24px; }
  .title { font-size:18px; font-weight:700; color:#ff6b6b; margin-bottom:10px; }
  .text { font-size:13px; line-height:1.5; opacity:.9; }
  .detail { margin-top:14px; font-size:11px; opacity:.6; word-break:break-word; white-space:pre-wrap; }
</style>
</head>
<body>
  <div class="box">
    <div class="title">Не вдалося запустити лаунчер</div>
    <div class="text" id="text"></div>
    <div class="detail" id="detail"></div>
  </div>
  <script>
    (function () {
      var q = new URLSearchParams(location.search);
      var component = q.get('component') || 'критичний компонент';
      var detail = q.get('detail') || '';
      var installer = q.get('installer') || 'встановлювач лаунчера';
      var el = document.getElementById('text');
      // Побудова через createElement/textContent (не innerHTML) — component
      // і detail приходять від showFatalError (Go), не від мережі чи
      // фронтенду, але про всяк випадок не варто інтерпретувати їх як HTML
      // (наприклад, детальний текст помилки може містити символи "<"/">").
      var b = document.createElement('b');
      b.textContent = component;
      el.appendChild(document.createTextNode('Компонент '));
      el.appendChild(b);
      el.appendChild(document.createTextNode(' не завантажився. Швидше за все, встановлення було перервано або файл пошкоджено.'));
      el.appendChild(document.createElement('br'));
      el.appendChild(document.createElement('br'));
      el.appendChild(document.createTextNode('Перевстановіть лаунчер заново (' + installer + ').'));
      if (detail) {
        document.getElementById('detail').textContent = detail;
      }
    })();
  </script>
</body>
</html>`

func updaterFrontendRoot() string {
	dir := filepath.Join(exeDir(), "updater-frontend")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return ""
}

// serveIndex — віддає index.html з указаної теки (або 404).
func serveIndex(w http.ResponseWriter, r *http.Request, root string) bool {
	return serveFile(w, r, root, "index.html")
}

// serveFile віддає файл з root, якщо він існує (не тека).
func serveFile(w http.ResponseWriter, r *http.Request, root, rel string) bool {
	if root == "" {
		return false
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	f, err := os.Open(full)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	w.Header().Set("Content-Type", mimeTypeFor(full))
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, filepath.Base(full), st.ModTime(), f)
	return true
}

// mimeTypeFor — простий Content-Type за розширенням (для asset-сервера).
func mimeTypeFor(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".map":
		return "application/json"
	default:
		return "application/octet-stream"
	}
}

// assetHandler — disk-first asset-сервер для Wails (AssetOptions.Handler).
func assetHandler() http.Handler {
	return assetHandlerWithRoots(frontendRoot(), updaterFrontendRoot())
}

// assetHandlerWithRoots — assetHandler з явно заданими теками (для тестів).
func assetHandlerWithRoots(feRoot, ueRoot string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if p == "fatal-error.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(fatalErrorHTML))
			return
		}
		if p == "updater-splash.html" {
			if !serveIndex(w, r, ueRoot) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(updaterSplashHTML))
			}
			return
		}
		if serveFile(w, r, feRoot, p) {
			return
		}
		if serveFile(w, r, ueRoot, p) {
			return
		}
		http.NotFound(w, r)
	})
}
