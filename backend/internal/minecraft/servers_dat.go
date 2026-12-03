package minecraft

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"shaurma-launcher-backend/internal/atomicfile"
	"strings"
)

// ServerEntry — один сервер з servers.dat збірки.
type ServerEntry struct {
	Name                   string
	IP                     string
	Icon                   string
	AcceptTextures         byte
	AcceptTexturesSet      bool
	Hidden                 bool
	HiddenSet              bool
	RequiredPackSkipped    bool
	RequiredPackSkippedSet bool
}

// Visible — чи гра показує цей запис у списку «Мультиплеєр».
func (e ServerEntry) Visible() bool { return !e.Hidden }

// Unhide робить запис видимим у грі.
func (e *ServerEntry) Unhide() {
	if e.Hidden {
		e.Hidden = false
	}
}

// ReadServersDat читає servers.dat і повертає список серверів (порядок збереження у файлі).
func ReadServersDat(path string) ([]ServerEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	data, err := maybeUngzip(raw)
	if err != nil {
		return nil, err
	}
	return parseServersNBT(data)
}

// WriteServersDat перезаписує servers.dat повним списком серверів.
func WriteServersDat(path string, entries []ServerEntry) error {
	data := encodeServersNBT(entries)
	return atomicfile.WriteFile(path, data, 0o644)
}

// EnsureOfficialServer гарантує.
func EnsureOfficialServer(path, serverName, serverIP string) (bool, error) {
	serverIP = strings.TrimSpace(serverIP)
	if serverIP == "" {
		return false, nil
	}
	entries, err := ReadServersDat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return false, nil
		}
		entries = nil
	}
	visible := 0
	for _, e := range entries {
		if e.Visible() {
			visible++
		}
	}
	if visible > 0 {
		return false, nil
	}
	for i, e := range entries {
		if strings.EqualFold(strings.TrimSpace(e.IP), serverIP) {
			entries[i].Unhide()
			if err := WriteServersDat(path, entries); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	name := strings.TrimSpace(serverName)
	if name == "" {
		name = serverIP
	}
	if err := WriteServersDat(path, []ServerEntry{{Name: name, IP: serverIP}}); err != nil {
		return false, err
	}
	return true, nil
}

func SyncOfficialServer(path, serverName, serverIP, prevIP string) (changed bool, oldIP string, err error) {
	serverIP = strings.TrimSpace(serverIP)
	if serverIP == "" {
		return false, "", nil
	}
	prevIP = strings.TrimSpace(prevIP)
	name := strings.TrimSpace(serverName)

	entries, rerr := ReadServersDat(path)
	if rerr != nil {
		if !os.IsNotExist(rerr) {
			return false, "", nil
		}
		entries = nil
	}

	for i, e := range entries {
		if strings.EqualFold(strings.TrimSpace(e.IP), serverIP) {
			if e.Visible() {
				return false, "", nil
			}
			entries[i].Unhide()
			if err := WriteServersDat(path, entries); err != nil {
				return false, "", err
			}
			return true, "", nil
		}
	}

	idx := -1
	if prevIP != "" {
		for i, e := range entries {
			if strings.EqualFold(strings.TrimSpace(e.IP), prevIP) {
				idx = i
				break
			}
		}
	}
	if idx < 0 && name != "" {
		for i, e := range entries {
			if strings.EqualFold(strings.TrimSpace(e.Name), name) {
				idx = i
				break
			}
		}
	}

	if idx >= 0 {
		oldIP = entries[idx].IP
		entries[idx].IP = serverIP
		entries[idx].Unhide()
	} else {
		if name == "" {
			name = serverIP
		}
		entries = append([]ServerEntry{{Name: name, IP: serverIP}}, entries...)
	}
	if err := WriteServersDat(path, entries); err != nil {
		return false, "", err
	}
	return true, oldIP, nil
}

// maybeUngzip розпаковує дані.
func maybeUngzip(data []byte) ([]byte, error) {
	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		return io.ReadAll(gz)
	}
	return data, nil
}

type nbtReader struct {
	data []byte
	off  int
}

func (r *nbtReader) readByte() byte {
	b := r.data[r.off]
	r.off++
	return b
}

func (r *nbtReader) readInt32() int32 {
	v := binary.BigEndian.Uint32(r.data[r.off:])
	r.off += 4
	return int32(v)
}

func (r *nbtReader) readString() string {
	n := int(binary.BigEndian.Uint16(r.data[r.off:]))
	r.off += 2
	s := string(r.data[r.off : r.off+n])
	r.off += n
	return s
}

// readValue пропускає значення заданого NBT-типу.
func (r *nbtReader) readValue(t byte) {
	switch t {
	case 0x01:
		r.off++
	case 0x02:
		r.off += 2
	case 0x03:
		r.off += 4
	case 0x04:
		r.off += 8
	case 0x05:
		r.off += 4
	case 0x06:
		r.off += 8
	case 0x07:
		n := int(r.readInt32())
		r.off += n
	case 0x08:
		r.readString()
	case 0x09:
		et := r.readByte()
		n := int(r.readInt32())
		for i := 0; i < n; i++ {
			r.readValue(et)
		}
	case 0x0A:
		r.readCompound(nil)
	case 0x0B:
		n := int(r.readInt32())
		r.off += n * 4
	case 0x0C:
		n := int(r.readInt32())
		r.off += n * 8
	}
}

// readCompound читає вміст compound: пари (тип, ім'я, значення) до End (0).
func (r *nbtReader) readCompound(fn func(name string, t byte)) {
	for {
		t := r.readByte()
		if t == 0 {
			return
		}
		name := r.readString()
		if fn != nil {
			fn(name, t)
		} else {
			r.readValue(t)
		}
	}
}

func parseServersNBT(data []byte) ([]ServerEntry, error) {
	if len(data) < 3 || data[0] != 0x0A {
		return nil, fmt.Errorf("не NBT compound")
	}
	r := &nbtReader{data: data}
	r.readByte()
	r.readString()

	var out []ServerEntry
	r.readCompound(func(name string, t byte) {
		if name != "servers" || t != 0x09 {
			r.readValue(t)
			return
		}
		elemType := r.readByte()
		count := int(r.readInt32())
		for i := 0; i < count; i++ {
			if elemType != 0x0A {
				r.readValue(elemType)
				continue
			}
			e := ServerEntry{}
			r.readCompound(func(k string, kt byte) {
				switch k {
				case "name":
					e.Name = r.readString()
				case "ip":
					e.IP = r.readString()
				case "icon":
					e.Icon = r.readString()
				case "acceptTextures":
					e.AcceptTextures = r.readByte()
					e.AcceptTexturesSet = true
				case "hidden":
					e.Hidden = r.readByte() != 0
					e.HiddenSet = true
				case "requiredPackSkipped":
					e.RequiredPackSkipped = r.readByte() != 0
					e.RequiredPackSkippedSet = true
				default:
					r.readValue(kt)
				}
			})
			if e.IP != "" {
				out = append(out, e)
			}
		}
	})
	return out, nil
}

func writeNBTString(b *bytes.Buffer, s string) {
	n := len(s)
	if n > 0xFFFF {
		n = 0xFFFF
		s = s[:n]
	}
	b.WriteByte(byte(n >> 8))
	b.WriteByte(byte(n))
	b.WriteString(s)
}

func writeNBTInt32(b *bytes.Buffer, v int32) {
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], uint32(v))
	b.Write(tmp[:])
}

// encodeServersNBT будує повний NBT-документ (без gzip) зі списком серверів.
func encodeServersNBT(entries []ServerEntry) []byte {
	var b bytes.Buffer
	b.WriteByte(0x0A)
	writeNBTString(&b, "")

	b.WriteByte(0x09)
	writeNBTString(&b, "servers")
	b.WriteByte(0x0A)
	writeNBTInt32(&b, int32(len(entries)))

	for _, e := range entries {
		b.WriteByte(0x08)
		writeNBTString(&b, "name")
		writeNBTString(&b, e.Name)

		b.WriteByte(0x08)
		writeNBTString(&b, "ip")
		writeNBTString(&b, e.IP)

		if e.Icon != "" {
			b.WriteByte(0x08)
			writeNBTString(&b, "icon")
			writeNBTString(&b, e.Icon)
		}
		if e.AcceptTexturesSet {
			b.WriteByte(0x01)
			writeNBTString(&b, "acceptTextures")
			b.WriteByte(e.AcceptTextures)
		}
		if e.HiddenSet {
			b.WriteByte(0x01)
			writeNBTString(&b, "hidden")
			if e.Hidden {
				b.WriteByte(1)
			} else {
				b.WriteByte(0)
			}
		}
		if e.RequiredPackSkippedSet {
			b.WriteByte(0x01)
			writeNBTString(&b, "requiredPackSkipped")
			if e.RequiredPackSkipped {
				b.WriteByte(1)
			} else {
				b.WriteByte(0)
			}
		}
		b.WriteByte(0x00)
	}
	b.WriteByte(0x00)
	return b.Bytes()
}
