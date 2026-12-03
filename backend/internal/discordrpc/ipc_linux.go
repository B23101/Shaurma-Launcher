//go:build linux

package discordrpc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const writeTimeout = 10 * time.Second

// ipcConn — відкритий Unix-сокет до Discord IPC.
type ipcConn struct {
	conn    net.Conn
	closeMu sync.Mutex
	closed  bool
}

// socketCandidates повертає можливі базові теки для Discord IPC-сокетів у порядку пріоритету.
func socketCandidates() []string {
	var dirs []string
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		dirs = append(dirs, xdg, filepath.Join(xdg, "app", "com.discordapp.Discord"))
	}
	dirs = append(dirs, "/tmp")
	return dirs
}

// ipcDial перебирає всі можливі сокети discord-ipc-0..9 у кожній з кандидатних тек.
func ipcDial() (*ipcConn, error) {
	var lastErr error = errors.New("discord ipc недоступний")
	for _, dir := range socketCandidates() {
		for i := 0; i < 10; i++ {
			path := filepath.Join(dir, fmt.Sprintf("discord-ipc-%d", i))
			if _, err := os.Stat(path); err != nil {
				continue
			}
			c, err := net.DialTimeout("unix", path, 2*time.Second)
			if err != nil {
				lastErr = err
				continue
			}
			return &ipcConn{conn: c}, nil
		}
	}
	return nil, lastErr
}

// write шле фрейм [opcode][length][payload] з таймаутом запису — той самий контракт, що й Windows-версія.
func (c *ipcConn) write(op uint32, payload []byte) error {
	if c.conn == nil {
		return errors.New("discord ipc: not connected")
	}
	buf := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint32(buf[0:4], op)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(payload)))
	copy(buf[8:], payload)

	if err := c.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	_, err := c.conn.Write(buf)
	return err
}

// read читає сирі байти.
func (c *ipcConn) read(buf []byte) (int, error) {
	if c.conn == nil {
		return 0, errors.New("discord ipc: not connected")
	}
	if err := c.conn.SetReadDeadline(time.Time{}); err != nil {
		return 0, err
	}
	return c.conn.Read(buf)
}

// close розриває з'єднання.
func (c *ipcConn) close() {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed || c.conn == nil {
		return
	}
	_ = c.conn.Close()
	c.closed = true
}
