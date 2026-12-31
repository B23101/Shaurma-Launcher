// diag.go — людські пояснення причин збоїв P2P для launcher.log.
package p2p

import (
	"context"
	"errors"
	"strings"
)

// explainListenErr пояснює, чому не вдалося зайняти адресу:порт (net.Listen).
func explainListenErr(addr string, err error) string {
	if err == nil {
		return ""
	}
	m := strings.ToLower(err.Error())
	switch {
	case strings.Contains(m, "address already in use"),
		strings.Contains(m, "only one usage of each socket address"),
		strings.Contains(m, "10048"):
		return "ПОРТ ЗАЙНЯТИЙ: " + addr + " уже слухає інша програма (локальний Minecraft-сервер на 25565, " +
			"друга копія лаунчера, VPN/проксі). Закрийте її — поки порт зайнятий, гості отримують «Connection refused»"
	case strings.Contains(m, "forbidden by its access permissions"),
		strings.Contains(m, "permission denied"),
		strings.Contains(m, "10013"):
		return "ОС ЗАБОРОНИЛА слухати " + addr + ": порт зарезервований (Windows excluded port range / Hyper-V / WSL — " +
			"перевірте `netsh interface ipv4 show excludedportrange protocol=tcp`) або блокує антивірус/файрвол"
	case strings.Contains(m, "cannot assign requested address"),
		strings.Contains(m, "can't assign requested address"),
		strings.Contains(m, "10049"):
		return "У ОС НЕМАЄ адреси 127.0.0.2 (типово для macOS): виконайте `sudo ifconfig lo0 alias 127.0.0.2 up`. " +
			"Без неї P2P-адреси неможливо відкрити"
	}
	return "невідома причина відмови ОС при відкритті порту " + addr
}

// explainLobbyErr пояснює збій запиту до lobby (резолв адреси хоста, auth key).
func explainLobbyErr(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrAddressNotFound) {
		return "адреси НЕМАЄ в lobby: її ніколи не створювали, вона протухла (30 днів без активності) або гравець ввів її з помилкою"
	}
	var le *LobbyError
	if errors.As(err, &le) {
		switch {
		case le.IsGateDenied() && strings.Contains(le.Base, "workers.dev"):
			return "запит /p2p/* пішов НЕ на VPS, а на Worker (" + le.Base + "), який цих маршрутів не обслуговує — " +
				"пул VPS-вузлів не встиг завантажитись (збій DNS/мережі на старті). Перезапустіть лаунчер, коли мережа працює"
		case le.IsGateDenied():
			src := le.Source
			if src == "" {
				src = "невідомо"
			}
			return "403 БЕЗ пояснення (код=" + le.Code + ", джерело: " + src + "): відсікання ШЛЮЗУ/Cloudflare ще до P2P-логіки, " +
				"а НЕ рішення власника кімнати. Перевірте на VPS ALLOW_TOKENLESS_GEN2 / LAUNCHER_TOKEN_SHA256, " +
				"у Cloudflare — Security → Events по /p2p/join/, а в клієнті — чи йдуть X-Shaurma-Client-Gen / X-Shaurma-Entitlement (див. «авторизація=» у рядку запиту)"
		case le.Status == 403 && errors.Is(le, ErrNotAllowed):
			return "VPS відмовив за режимом/списками кімнати (p2p_not_allowed): це рішення власника кімнати, режим доступу=" + le.Access
		case le.Status == 401:
			return "VPS вимагає вхід в акаунт Шаурми (401): JWT відсутній або протермінований — перезайдіть в акаунт"
		case le.Code == "p2p_not_configured":
			return "на сервері P2P не налаштований (немає Headscale) — проблема на боці сервера, а не гравця"
		case le.Status >= 500:
			return "помилка на боці сервера lobby (5xx) — повторити пізніше"
		}
	}
	var silent *noAnswerError
	unanswered := errors.As(err, &silent)
	if unanswered {
		err = silent.cause
	}
	m := strings.ToLower(err.Error())
	switch {
	case strings.Contains(m, "забагато спроб"):
		return "lobby обмежив запити з цього IP (rate-limit) — зачекати кілька хвилин"
	case strings.Contains(m, "http 401"), strings.Contains(m, "http 403"):
		return "lobby відповів 401/403 — причину дивіться за кодом і джерелом у рядку запиту до lobby"
	case unanswered:
		switch {
		case errors.Is(err, context.DeadlineExceeded), strings.Contains(m, "timeout"), strings.Contains(m, "deadline exceeded"):
			return "lobby НЕ ВІДПОВІВ вчасно: у гравця проблеми з інтернетом, або провайдер/VPN/файрвол блокує cdn-домен лаунчера"
		case strings.Contains(m, "no such host"), strings.Contains(m, "lookup"):
			return "НЕ ВДАЛОСЯ РЕЗОЛВНУТИ домен lobby (DNS): DNS провайдера/антивіруса блокує домен, спробуйте інший DNS (1.1.1.1 / 8.8.8.8)"
		case strings.Contains(m, "connection refused"), strings.Contains(m, "reset"), strings.Contains(m, "tls"), strings.Contains(m, "certificate"):
			return "З'ЄДНАННЯ З lobby обірване/заблоковане (файрвол, провайдер, TLS-перехоплення антивірусом)"
		}
		return "немає зв'язку з сервером lobby"
	}
	return ""
}

// explainDialErr пояснює збій tsnet-діалу до хоста.
func explainDialErr(err error) string {
	if err == nil {
		return ""
	}
	m := strings.ToLower(err.Error())
	switch {
	case strings.Contains(m, "connection refused"), strings.Contains(m, "actively refused"):
		return "хост У МЕРЕЖІ, але Minecraft-сервер на його порту НЕ слухає — сервер у хоста не запущений (або запущений на іншому порту)"
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(m, "timeout"), strings.Contains(m, "deadline exceeded"):
		return "ТАЙМ-АУТ: хост не відповідає в tailnet — його лаунчер закрито/завис, адреса в lobby застаріла, або між нами не встановився маршрут (файрвол/NAT блокує UDP)"
	case strings.Contains(m, "no route"), strings.Contains(m, "unreachable"):
		return "маршруту до хоста НЕМАЄ: хост уже вийшов із Headscale-мережі (його лаунчер закрито)"
	}
	return ""
}

// explainJoinErr пояснює збій входу, на якому б кроці він не стався.
func explainJoinErr(err error) string {
	if text := explainLobbyErr(err); text != "" {
		return text
	}
	var step *rejectErr
	if errors.As(err, &step) && step.reason == RejNetworkDown {
		return explainNodeErr(err)
	}
	return explainDialErr(err)
}

// explainNodeErr пояснює збій підйому гостьової tsnet-ноди.
func explainNodeErr(err error) string {
	if err == nil {
		return ""
	}
	m := strings.ToLower(err.Error())
	switch {
	case strings.Contains(m, "auth key"):
		return "не вдалося отримати auth key з lobby — без нього нода не зареєструється в Headscale: " + explainLobbyErr(err)
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(m, "deadline exceeded"), strings.Contains(m, "timeout"):
		return "Headscale (vpn.shaurma-launcher.org) не відповів за відведений час: заблоковано провайдером/файрволом (потрібен HTTPS до vpn.shaurma-launcher.org і UDP) або сервер лежить"
	case strings.Contains(m, "no such host"), strings.Contains(m, "lookup"):
		return "DNS не резолвить vpn.shaurma-launcher.org — змініть DNS або перевірте, що домен не блокується"
	}
	return ""
}

// withHint склеює сирий текст помилки з поясненням (якщо воно є).
func withHint(err error, hint string) string {
	if hint == "" {
		return err.Error()
	}
	return err.Error() + "  ⇒ " + hint
}
