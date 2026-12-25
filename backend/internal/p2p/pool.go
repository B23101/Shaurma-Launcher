// pool.go — пул ізольованих локальних loopback-адрес для нової P2P-схеми "розумного маршрутизатора".
package p2p

import (
	"fmt"
	"sync"
)

// MaxConcurrentRooms — скільки кімнат гість тримає відкритими одночасно.
const MaxConcurrentRooms = 3

// ipPoolBase — з цієї адреси починається видача.
var ipPoolBase = [4]byte{127, 0, 0, 3}

// ErrPoolExhausted повертається, коли всі MaxConcurrentRooms адрес вже зайняті іншими кімнатами і вільної немає.
var ErrPoolExhausted = fmt.Errorf("p2p: досягнуто ліміту %d одночасних P2P-серверів", MaxConcurrentRooms)

// localIPPool — потокобезпечний розподільник 127.0.0.3..127.0.0.(2+N).
type localIPPool struct {
	mu   sync.Mutex
	used map[string]string
}

func newLocalIPPool() *localIPPool {
	return &localIPPool{used: make(map[string]string, MaxConcurrentRooms)}
}

// acquire повертає вже виділену адресу для цього ключа кімнати.
func (p *localIPPool) acquire(roomKey string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for ip, owner := range p.used {
		if owner == roomKey {
			return ip, nil
		}
	}
	if len(p.used) >= MaxConcurrentRooms {
		return "", ErrPoolExhausted
	}
	for i := 0; i < MaxConcurrentRooms; i++ {
		ip := nthLoopbackIP(i)
		if _, taken := p.used[ip]; !taken {
			p.used[ip] = roomKey
			return ip, nil
		}
	}
	return "", ErrPoolExhausted
}

// release звільняє адресу, закріплену за roomKey (закриття кімнати/сесії).
func (p *localIPPool) release(roomKey string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for ip, owner := range p.used {
		if owner == roomKey {
			delete(p.used, ip)
			return
		}
	}
}

// count — скільки кімнат зараз активні (для показу "2/3" у статусі UI).
func (p *localIPPool) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.used)
}

// nthLoopbackIP — i=0 -> "127.0.0.3", i=1 -> "127.0.0.4", ...
func nthLoopbackIP(i int) string {
	b := ipPoolBase
	b[3] += byte(i)
	return fmt.Sprintf("%d.%d.%d.%d", b[0], b[1], b[2], b[3])
}
