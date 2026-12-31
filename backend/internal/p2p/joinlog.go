// joinlog.go — журнал входів на P2P-сервери: кожна спроба зайти в гру і точна причина, якщо не пустило.
// Гравець бачить його у вікні «З'єднання» і може скопіювати як текст. Файл лежить лише на цьому ПК.
package p2p

import (
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
)

const (
	joinLogFile = "joins.json"
	joinLogMax  = 50
	// joinDetailMax — рядків пояснення в одній спробі.
	joinDetailMax = 6
	// joinExplainWindow — як довго до невдалої спроби ще можна дописати результат діагностики.
	joinExplainWindow = time.Minute
)

// Стани спроби входу.
const (
	JoinTrying = "trying"
	JoinOK     = "ok"
	JoinFailed = "failed"
)

// JoinAttempt — одна спроба зайти в гру за P2P-адресою.
type JoinAttempt struct {
	ID      string   `json:"id"`
	At      int64    `json:"at"`
	Address string   `json:"address"` // кінець закрито: повна адреса пускає на сервер
	State   string   `json:"state"`
	Reason  string   `json:"reason,omitempty"` // ключ RejectReason
	Local   bool     `json:"local,omitempty"`  // сервер працює на цьому ж ПК
	TookMs  int64    `json:"tookMs"`           // від натискання «Приєднатися» до відповіді сервера чи відмови
	Details []string `json:"details,omitempty"`
}

// joinLog тримає останні спроби, найновіші в кінці.
type joinLog struct {
	path    string
	changed func()

	mu     sync.Mutex
	loaded bool
	list   []JoinAttempt
}

func newJoinLog(dir string) *joinLog { return &joinLog{path: filepath.Join(dir, joinLogFile)} }

func (l *joinLog) loadLocked() {
	if l.loaded {
		return
	}
	l.loaded = true
	raw, err := os.ReadFile(l.path)
	if err != nil || json.Unmarshal(raw, &l.list) != nil {
		l.list = nil
		return
	}
	for i := range l.list {
		if l.list[i].State == JoinTrying { // лаунчер закрили посеред входу
			l.list[i].State, l.list[i].Reason = JoinFailed, RejectKey(RejInternal)
		}
	}
}

func (l *joinLog) saveLocked() {
	raw, err := json.Marshal(l.list)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err == nil {
		err = os.WriteFile(l.path, raw, 0o600)
	}
	if err != nil {
		launchlog.Warn(compGuest, "журнал P2P-входів не збережено: %v", err)
	}
}

// edit міняє список під замком, зберігає його й сповіщає інтерфейс.
func (l *joinLog) edit(do func() bool) {
	l.mu.Lock()
	l.loadLocked()
	changed := do()
	if changed {
		l.saveLocked()
	}
	notify := l.changed
	l.mu.Unlock()
	if changed && notify != nil {
		notify()
	}
}

// joinTry — спроба, яка ще триває. nil дозволений: тоді нічого не записується.
type joinTry struct {
	log     *joinLog
	id      string
	started time.Time
	once    sync.Once
}

func (l *joinLog) begin(id, address string) *joinTry {
	if l == nil {
		return nil
	}
	t := &joinTry{log: l, id: id + "-" + randomSuffix(), started: time.Now()}
	l.edit(func() bool {
		l.list = append(l.list, JoinAttempt{ID: t.id, At: t.started.UnixMilli(), Address: maskAddress(address), State: JoinTrying})
		if extra := len(l.list) - joinLogMax; extra > 0 {
			l.list = slices.Delete(l.list, 0, extra)
		}
		return true
	})
	return t
}

func (t *joinTry) finish(change func(*JoinAttempt)) {
	if t == nil {
		return
	}
	t.once.Do(func() {
		t.log.edit(func() bool {
			for i := range t.log.list {
				if a := &t.log.list[i]; a.ID == t.id {
					a.TookMs = time.Since(t.started).Milliseconds()
					change(a)
					return true
				}
			}
			return false
		})
	})
}

func (t *joinTry) ok(local bool) {
	t.finish(func(a *JoinAttempt) { a.State, a.Local = JoinOK, local })
}

// fail записує причину для гравця й технічні пояснення для того, хто розбиратиметься.
func (t *joinTry) fail(reason RejectReason, details ...string) {
	t.finish(func(a *JoinAttempt) {
		a.State, a.Reason = JoinFailed, RejectKey(reason)
		for _, d := range details {
			a.addDetail(d)
		}
	})
}

func (a *JoinAttempt) addDetail(text string) {
	text = cleanDetail(text)
	if text != "" && len(a.Details) < joinDetailMax && !slices.Contains(a.Details, text) {
		a.Details = append(a.Details, text)
	}
}

// explain дописує пояснення до щойно невдалої спроби: діагностика мережі закінчується пізніше за відмову.
func (l *joinLog) explain(address, text string) {
	if l == nil || text == "" {
		return
	}
	masked := maskAddress(address)
	l.edit(func() bool {
		for i := len(l.list) - 1; i >= 0; i-- {
			a := &l.list[i]
			if time.Since(time.UnixMilli(a.At)) > joinExplainWindow {
				return false
			}
			if a.Address == masked && a.State == JoinFailed {
				before := len(a.Details)
				a.addDetail(text)
				return len(a.Details) != before
			}
		}
		return false
	})
}

// recent — спроби, найновіші першими.
func (l *joinLog) recent() []JoinAttempt {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	out := make([]JoinAttempt, 0, len(l.list))
	for i := len(l.list) - 1; i >= 0; i-- {
		a := l.list[i]
		a.Details = slices.Clone(a.Details)
		out = append(out, a)
	}
	return out
}

func (l *joinLog) clear() {
	l.edit(func() bool { had := len(l.list) > 0; l.list = nil; return had })
}

// maskAddress лишає назву й перші дві цифри: «prlool-482917» → «prlool-48••••». За цим власник сервера впізнає
// адресу, а зайти за нею не можна.
func maskAddress(address string) string {
	address, _, _ = strings.Cut(address, "\x00") // модифікована гра дописує сюди свої мітки
	address = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(address)), "."+PlaySuffix)
	if len(address) > 64 {
		address = strings.ToValidUTF8(address[:64], "")
	}
	cut := strings.LastIndex(address, "-")
	if cut < 0 || len(address)-cut <= 3 {
		return address
	}
	return address[:cut+3] + strings.Repeat("•", len(address)-cut-3)
}

var (
	detailIPRe      = regexp.MustCompile(`\[?(?:[0-9a-fA-F]{0,4}:){2,}[0-9a-fA-F.]*(?:%\w+)?\]?|\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	detailAddressRe = regexp.MustCompile(`\b[a-z0-9][a-z0-9-]{1,23}-\d{6}\b`)
	virtualNet      = netip.MustParsePrefix("100.64.0.0/10")
)

// cleanDetail готує технічний текст до копіювання: без ключів, повних адрес кімнат і справжніх IP. Адреси
// P2P-мережі й самого ПК лишаються: з інтернету вони недосяжні, а без них причину не знайти.
func cleanDetail(text string) string {
	text = strings.Join(strings.Fields(redactSecrets(text)), " ")
	text = detailAddressRe.ReplaceAllStringFunc(text, maskAddress)
	text = detailIPRe.ReplaceAllStringFunc(text, func(found string) string {
		ip, err := netip.ParseAddr(strings.Trim(found, "[]"))
		switch {
		case err != nil: // час «12:30:45» теж схожий на IPv6
			return found
		case ip.IsLoopback(), ip.IsUnspecified(), virtualNet.Contains(ip):
			return found
		}
		return "‹IP›"
	})
	if r := []rune(text); len(r) > 400 {
		text = string(r[:400]) + "…"
	}
	return text
}
