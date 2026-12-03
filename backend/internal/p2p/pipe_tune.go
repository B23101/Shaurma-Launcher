// pipe_tune.go — згладжування P2P-тунелю: менше мікро-пауз і стрибків пінгу.
package p2p

import (
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"

	"tailscale.com/tsnet"
)

const (
	pipeBufSize     = 32 << 10
	tcpKeepAliveGap = 20 * time.Second

	pipeHalfCloseGrace = 8 * time.Second
)

var pipeBufPool = sync.Pool{New: func() any {
	b := make([]byte, pipeBufSize)
	return &b
}}

// copyPooled — io.Copy з буфером із пулу.
func copyPooled(dst io.Writer, src io.Reader) (written int64, err error) {
	bp := pipeBufPool.Get().(*[]byte)
	defer pipeBufPool.Put(bp)
	buf := *bp
	for {
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
			}
			if ew != nil {
				return written, ew
			}
			if nw != nr {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if er != io.EOF {
				err = er
			}
			return written, err
		}
	}
}

// tuneConn вмикає TCP_NODELAY і keepalive там, де з'єднання — звичайний TCP.
func tuneConn(c net.Conn) {
	tc, ok := c.(*net.TCPConn)
	if !ok {
		return
	}
	_ = tc.SetNoDelay(true)
	_ = tc.SetKeepAlive(true)
	_ = tc.SetKeepAlivePeriod(tcpKeepAliveGap)
}

var (
	warmMu   sync.Mutex
	warmLast = map[string]time.Time{}
)

// warmDirectPath у фоні шле кілька disco-пінгів до хоста.
func warmDirectPath(ts *tsnet.Server, hostIP, tag string) {
	if ts == nil || hostIP == "" {
		return
	}
	if _, err := netip.ParseAddr(hostIP); err != nil {
		return
	}
	warmMu.Lock()
	if t, ok := warmLast[hostIP]; ok && time.Since(t) < 45*time.Second {
		warmMu.Unlock()
		return
	}
	warmLast[hostIP] = time.Now()
	warmMu.Unlock()

	go func() {
		defer crashguard.Recover("warmDirectPath")
		var last int
		for i := 0; i < 4; i++ {
			_, ms := pingPeer(ts, hostIP, 3*time.Second)
			if ms > 0 {
				last = ms
			}
			time.Sleep(600 * time.Millisecond)
		}
		launchlog.Debug(compGuest, "[%s] прогрів шляху до %s: останній пінг %dms", tag, hostIP, last)
	}()
}
