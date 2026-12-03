//go:build windows

package discordrpc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

const writeTimeout = 10 * time.Second

// ipcConn — відкритий named pipe з overlapped I/O.
type ipcConn struct {
	handle   windows.Handle
	readEvt  windows.Handle
	writeEvt windows.Handle
	writeMu  sync.Mutex
	closeMu  sync.Mutex

	writeOl  windows.Overlapped
	writeBuf []byte
	writeN   uint32

	readOl  windows.Overlapped
	readBuf []byte
	readN   uint32
}

// ipcDial намагається відкрити один із Discord IPC pipe (0..9).
func ipcDial() (*ipcConn, error) {
	var lastErr error = errors.New("discord ipc недоступний")
	for i := 0; i < 10; i++ {
		name, _ := windows.UTF16PtrFromString(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i))
		h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			re, e1 := windows.CreateEvent(nil, 1, 0, nil)
			we, e2 := windows.CreateEvent(nil, 1, 0, nil)
			if e1 != nil || e2 != nil {
				if re != 0 {
					windows.CloseHandle(re)
				}
				if we != 0 {
					windows.CloseHandle(we)
				}
				windows.CloseHandle(h)
				return nil, errors.New("discord ipc: CreateEvent failed")
			}
			return &ipcConn{handle: h, readEvt: re, writeEvt: we}, nil
		}
		if err == windows.ERROR_PIPE_BUSY {
			for attempt := 0; attempt < 5; attempt++ {
				time.Sleep(200 * time.Millisecond)
				h2, err2 := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
				if err2 == nil {
					re, e1 := windows.CreateEvent(nil, 1, 0, nil)
					we, e2 := windows.CreateEvent(nil, 1, 0, nil)
					if e1 != nil || e2 != nil {
						if re != 0 {
							windows.CloseHandle(re)
						}
						if we != 0 {
							windows.CloseHandle(we)
						}
						windows.CloseHandle(h2)
						return nil, errors.New("discord ipc: CreateEvent failed")
					}
					return &ipcConn{handle: h2, readEvt: re, writeEvt: we}, nil
				}
				if err2 != windows.ERROR_PIPE_BUSY {
					break
				}
			}
			lastErr = err
			continue
		}
		if err != windows.ERROR_FILE_NOT_FOUND {
			lastErr = err
		}
	}
	return nil, lastErr
}

// write шле фрейм [opcode uint32][length uint32][payload] через overlapped WriteFile з таймаутом.
func (c *ipcConn) write(op uint32, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	h := c.handle
	if h == 0 {
		return errors.New("discord ipc: not connected")
	}
	need := 8 + len(payload)
	if cap(c.writeBuf) < need {
		c.writeBuf = make([]byte, need)
	}
	buf := c.writeBuf[:need]
	binary.LittleEndian.PutUint32(buf[0:4], op)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(payload)))
	copy(buf[8:], payload)

	ol := &c.writeOl
	*ol = windows.Overlapped{}
	ol.HEvent = c.writeEvt
	windows.ResetEvent(c.writeEvt)
	c.writeN = 0

	err := windows.WriteFile(h, buf, &c.writeN, ol)
	if err == windows.ERROR_IO_PENDING {
		w, werr := windows.WaitForSingleObject(c.writeEvt, uint32(writeTimeout/time.Millisecond))
		if werr != nil || w != windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(h, ol)
			var dummy uint32
			_ = windows.GetOverlappedResult(h, ol, &dummy, true)
			if werr != nil {
				return werr
			}
			return fmt.Errorf("discord ipc: write timeout")
		}
		if gerr := windows.GetOverlappedResult(h, ol, &c.writeN, true); gerr != nil {
			return gerr
		}
		return nil
	}
	return err
}

// read читає сирі байти через overlapped ReadFile (блокуючий).
func (c *ipcConn) read(buf []byte) (int, error) {
	h := c.handle
	if h == 0 {
		return 0, errors.New("discord ipc: not connected")
	}
	if cap(c.readBuf) < len(buf) {
		c.readBuf = make([]byte, len(buf))
	}
	rbuf := c.readBuf[:len(buf)]

	ol := &c.readOl
	*ol = windows.Overlapped{}
	ol.HEvent = c.readEvt
	windows.ResetEvent(c.readEvt)
	c.readN = 0

	err := windows.ReadFile(h, rbuf, &c.readN, ol)
	if err == windows.ERROR_IO_PENDING {
		if _, werr := windows.WaitForSingleObject(c.readEvt, windows.INFINITE); werr != nil {
			_ = windows.CancelIoEx(h, ol)
			var dummy uint32
			_ = windows.GetOverlappedResult(h, ol, &dummy, true)
			return 0, werr
		}
		if gerr := windows.GetOverlappedResult(h, ol, &c.readN, true); gerr != nil {
			return 0, gerr
		}
	} else if err != nil {
		return 0, err
	}
	n := int(c.readN)
	if n > len(buf) {
		n = len(buf)
	}
	copy(buf, rbuf[:n])
	return n, nil
}

func (c *ipcConn) close() {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.handle != 0 {
		_ = windows.CancelIoEx(c.handle, nil)
		windows.CloseHandle(c.handle)
		c.handle = 0
	}
	if c.readEvt != 0 {
		windows.CloseHandle(c.readEvt)
		c.readEvt = 0
	}
	if c.writeEvt != 0 {
		windows.CloseHandle(c.writeEvt)
		c.writeEvt = 0
	}
}
