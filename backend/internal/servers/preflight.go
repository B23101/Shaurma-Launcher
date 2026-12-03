// preflight.go — «розумний аналізатор» перед запуском сервера.
package servers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/sysinfo"
)

// Типи попереджень (kind) — за ними живуть перемикачі в налаштуваннях.
const (
	WarnKindPort  = "port"
	WarnKindRAM   = "ram"
	WarnKindJava  = "java"
	WarnKindEULA  = "eula"
	WarnKindDisk  = "disk"
	WarnKindCore  = "core"
	WarnKindCrash = "crash"
)

// ServerWarning — одне попередження аналізатора.
type ServerWarning struct {
	Kind      string `json:"kind"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
	Fatal     bool   `json:"fatal"`
	Ignorable bool   `json:"ignorable"`
}

// PreflightResult — результат аналізатора.
type PreflightResult struct {
	Warnings  []ServerWarning `json:"warnings"`
	CanStart  bool            `json:"canStart"`
	CheckedAt int64           `json:"checkedAt"`
}

// Preflight аналізує сервер перед запуском і повертає перелік проблем.
func (a *API) Preflight(id string) (PreflightResult, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return PreflightResult{}, err
	}
	res := PreflightResult{Warnings: []ServerWarning{}, CanStart: true, CheckedAt: NowMs()}
	add := func(w ServerWarning) {
		if w.Fatal {
			res.CanStart = false
		}
		res.Warnings = append(res.Warnings, w)
	}

	running := a.manager.IsRunning(id)

	if !running {
		port := a.effectiveServerPort(srv)
		if check := CheckPortFree(port, a.store.LoadAll(), id, a.manager.IsRunning); !check.Free {
			holder := check.Holder
			if holder == "" {
				holder = "інший процес"
			}
			add(ServerWarning{
				Kind:      WarnKindPort,
				Level:     "error",
				Message:   fmt.Sprintf("Порт %d зайнятий: %s", port, holder),
				Hint:      "Зупиніть процес, що тримає порт, або змініть server-port у вкладці «Властивості».",
				Fatal:     true,
				Ignorable: false,
			})
		}
	}

	if !running {
		ramCheck := CheckRAM(srv.RAMMB, a.getUsedRAM())
		if !ramCheck.Ok {
			add(ServerWarning{
				Kind:      WarnKindRAM,
				Level:     "warn",
				Message:   fmt.Sprintf("Мало вільної оперативки: серверу потрібно %d МБ, зараз вільно %d МБ", srv.RAMMB, ramCheck.Available),
				Hint:      "Можливі крахи або зависання світу. Зменшіть RAM сервера або закрийте інші програми.",
				Fatal:     false,
				Ignorable: true,
			})
		}
	}

	if srv.MCVersion != "" {
		if rec := JavaMajorForVersion(srv.MCVersion); rec > 0 && srv.JavaMajor > 0 && rec != srv.JavaMajor {
			if srv.JavaMajor < rec {
				add(ServerWarning{
					Kind:      WarnKindJava,
					Level:     "warn",
					Message:   fmt.Sprintf("Java %d, а для Minecraft %s рекомендована Java %d", srv.JavaMajor, srv.MCVersion, rec),
					Hint:      "Стара Java може не запустити це ядро. Змініть версію Java у налаштуваннях сервера.",
					Fatal:     false,
					Ignorable: true,
				})
			}
		}
	}
	if path, _ := FindJavaPath(srv.JavaMajor); path == "" {
		add(ServerWarning{
			Kind:      WarnKindJava,
			Level:     "info",
			Message:   fmt.Sprintf("Java %d ще не встановлена — лаунчер завантажить її перед стартом", srv.JavaMajor),
			Fatal:     false,
			Ignorable: false,
		})
	}

	if srv.Core != CoreVelocity {
		eulaPath := filepath.Join(srv.Dir, "eula.txt")
		ok := false
		if data, err := os.ReadFile(eulaPath); err == nil {
			ok = containsEULAtrue(string(data))
		}
		if !ok {
			add(ServerWarning{
				Kind:      WarnKindEULA,
				Level:     "error",
				Message:   "EULA Minecraft не прийнято (eula.txt)",
				Hint:      "Відкрийте вкладку «Файли» або створіть eula.txt з рядком eula=true.",
				Fatal:     true,
				Ignorable: false,
			})
		}
	}

	if !running {
		if free := sysinfo.Collect(srv.Dir).FreeDiskMB; free > 0 && free < 2048 {
			add(ServerWarning{
				Kind:      WarnKindDisk,
				Level:     "warn",
				Message:   fmt.Sprintf("На диску залишилось лише %d МБ вільного місця", free),
				Hint:      "Світ і логи пишуться на цей диск — при нестачі місця сервер може впасти.",
				Fatal:     false,
				Ignorable: true,
			})
		}
	}

	if !CoreInstalled(srv) {
		add(ServerWarning{
			Kind:      WarnKindCore,
			Level:     "info",
			Message:   fmt.Sprintf("Ядро %s ще не встановлено — лаунчер завантажить його перед першим стартом", CoreLabel(srv.Core)),
			Fatal:     false,
			Ignorable: false,
		})
	}

	if st := a.manager.GetStatus(id); st.Status == "crashed" || st.Status == "error" {
		msg := "Попередній запуск цього сервера завершився аварійно"
		if st.LastError != "" {
			msg += ": " + st.LastError
		}
		add(ServerWarning{
			Kind:      WarnKindCrash,
			Level:     "warn",
			Message:   msg,
			Hint:      "Відкрийте консоль — там останні рядки перед падінням.",
			Fatal:     false,
			Ignorable: true,
		})
	}

	return res, nil
}

// containsEULAtrue — чи в файлі є рядок eula=true (з пробілами навколо =).
func containsEULAtrue(data string) bool {
	for _, line := range strings.Split(data, "\n") {
		if strings.TrimSpace(line) == "eula=true" {
			return true
		}
	}
	return false
}
