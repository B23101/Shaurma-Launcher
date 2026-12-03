// disabled_notice.go — автовідповідач на вході P2P, коли гравець сам вимкнув P2P у лаунчері.
package p2p

import (
	"bufio"
	"net"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
)

// disabledHitGap — не частіше одного сигналу в лаунчер на цей проміжок.
const disabledHitGap = 5 * time.Second

type disabledNotice struct {
	ln         net.Listener
	playSuffix string
	onLogin    func(address string)
	lastHit    atomic.Int64
}

func startDisabledNotice(playSuffix string, onLogin func(address string)) (*disabledNotice, error) {
	ln, err := net.Listen("tcp", guestExternalAddr)
	if err != nil {
		return nil, err
	}
	d := &disabledNotice{ln: ln, playSuffix: playSuffix, onLogin: onLogin}
	go d.loop()
	return d, nil
}

func (d *disabledNotice) loop() {
	for {
		c, err := d.ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer crashguard.Recover("p2p.disabledNotice")
			d.serve(c)
		}()
	}
}

func (d *disabledNotice) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(c)
	hs, err := ReadHandshake(br)
	if err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	RejectClient(&bufConn{Conn: c, r: br}, hs.ProtocolVersion, hs.NextState, RejP2PDisabled, false)
	if hs.NextState == 1 || d.onLogin == nil {
		return
	}
	now := time.Now().UnixMilli()
	prev := d.lastHit.Load()
	if now-prev < disabledHitGap.Milliseconds() || !d.lastHit.CompareAndSwap(prev, now) {
		return
	}
	addr, _ := hs.Address(d.playSuffix)
	d.onLogin(addr)
}

func (d *disabledNotice) stop() {
	if d != nil && d.ln != nil {
		_ = d.ln.Close()
	}
}
