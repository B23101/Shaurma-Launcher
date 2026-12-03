// Package wakeproxy — «сторож» порту вимкненого Minecraft-сервера.
//
// Поки сервер вимкнений, сторож слухає його порт і відповідає як справжній сервер:
//   - пінг зі списку серверів → MOTD «Сервер спить — зайдіть, щоб запустити» (0/макс. гравців);
//   - спроба входу → гравця відключає з текстом «Сервер запускається…» і викликає OnJoin(нік).
//
// Перед запуском справжнього сервера сторожа зупиняють (Close), щоб звільнити порт. Через P2P це працює так само:
// тунель хоста веде на той самий локальний порт.
package wakeproxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// Texts — що бачить гравець.
type Texts struct {
	MOTD     string // у списку серверів, поки сервер вимкнений
	Starting string // при спробі зайти: сервер уже запускається
	Version  string // підпис «версії» у списку серверів
}

// Proxy — один сторож на один порт.
type Proxy struct {
	ln       net.Listener
	texts    Texts
	maxP     int
	onJoin   func(nick string)
	mu       sync.Mutex
	starting bool
	wg       sync.WaitGroup
}

// Listen займає порт і починає відповідати. onJoin викликається на першу спробу входу (далі — лише текст).
func Listen(addr string, texts Texts, maxPlayers int, onJoin func(nick string)) (*Proxy, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	p := &Proxy{ln: ln, texts: texts, maxP: maxPlayers, onJoin: onJoin}
	p.wg.Add(1)
	go p.serve()
	return p, nil
}

// Addr — фактична адреса (корисно, коли порт 0 у тестах).
func (p *Proxy) Addr() net.Addr { return p.ln.Addr() }

// Close звільняє порт і чекає завершення поточних з'єднань.
func (p *Proxy) Close() error {
	err := p.ln.Close()
	p.wg.Wait()
	return err
}

func (p *Proxy) serve() {
	defer p.wg.Done()
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(8 * time.Second))
			p.handle(c)
		}()
	}
}

func (p *Proxy) handle(c net.Conn) {
	r := bufio.NewReader(c)
	body, err := readPacket(r)
	if err != nil {
		return
	}
	br := bytes.NewReader(body)
	if id, _ := readVarInt(br); id != 0x00 {
		return
	}
	protocol, _ := readVarInt(br)
	_, _ = readString(br) // адреса
	var port [2]byte
	_, _ = io.ReadFull(br, port[:])
	next, err := readVarInt(br)
	if err != nil {
		return
	}
	switch next {
	case 1:
		p.status(c, r, protocol)
	case 2, 3:
		nick := ""
		if lb, err := readPacket(r); err == nil {
			lr := bytes.NewReader(lb)
			if id, _ := readVarInt(lr); id == 0x00 {
				nick, _ = readString(lr)
			}
		}
		p.mu.Lock()
		first := !p.starting
		p.starting = true
		p.mu.Unlock()
		_ = writePacket(c, 0x00, appendString(nil, chatJSON(p.texts.Starting)))
		if first && p.onJoin != nil {
			go p.onJoin(nick)
		}
	}
}

func (p *Proxy) status(c net.Conn, r *bufio.Reader, protocol int32) {
	for i := 0; i < 2; i++ {
		body, err := readPacket(r)
		if err != nil || len(body) == 0 {
			return
		}
		switch body[0] {
		case 0x00:
			p.mu.Lock()
			motd := p.texts.MOTD
			if p.starting {
				motd = p.texts.Starting
			}
			p.mu.Unlock()
			js, _ := json.Marshal(map[string]any{
				"version":     map[string]any{"name": p.texts.Version, "protocol": protocol},
				"players":     map[string]any{"max": p.maxP, "online": 0},
				"description": map[string]any{"text": motd},
			})
			_ = writePacket(c, 0x00, appendString(nil, string(js)))
		case 0x01:
			_ = writePacket(c, 0x01, body[1:])
			return
		}
	}
}

func chatJSON(s string) string { return `{"text":` + strconv.Quote(s) + `}` }

// ── мінімальний протокол ──

var errTooLong = errors.New("wakeproxy: завеликий пакет")

func readVarInt(r io.ByteReader) (int32, error) {
	var v uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint32(b&0x7f) << (7 * i)
		if b&0x80 == 0 {
			return int32(v), nil
		}
	}
	return 0, errTooLong
}

func appendVarInt(b []byte, v int32) []byte {
	u := uint32(v)
	for {
		if u&^0x7f == 0 {
			return append(b, byte(u))
		}
		b = append(b, byte(u&0x7f|0x80))
		u >>= 7
	}
}

func readString(r *bytes.Reader) (string, error) {
	n, err := readVarInt(r)
	if err != nil || n < 0 || int(n) > r.Len() {
		return "", errTooLong
	}
	buf := make([]byte, n)
	_, err = io.ReadFull(r, buf)
	return string(buf), err
}

func appendString(b []byte, s string) []byte { return append(appendVarInt(b, int32(len(s))), s...) }

func readPacket(r *bufio.Reader) ([]byte, error) {
	n, err := readVarInt(r)
	if err != nil {
		return nil, err
	}
	if n <= 0 || n > 64<<10 {
		return nil, errTooLong
	}
	buf := make([]byte, n)
	_, err = io.ReadFull(r, buf)
	return buf, err
}

func writePacket(w io.Writer, id int32, payload []byte) error {
	body := appendVarInt(nil, id)
	body = append(body, payload...)
	out := appendVarInt(nil, int32(len(body)))
	_, err := w.Write(append(out, body...))
	return err
}
