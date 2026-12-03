// handshake.go — розбір Minecraft Handshake-пакета (перший пакет з'єднання).
package p2p

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrNotHandshake — перший пакет з'єднання не є валідним Minecraft Handshake (id != 0x00) або даних недостатньо.
var ErrNotHandshake = errors.New("p2p: перший пакет не є Minecraft handshake")

// maxHandshakeFrame — верхня межа розміру самого хендшейк-фрейму.
const maxHandshakeFrame = 2048

// maxServerAddressLen — Minecraft-протокол сам обмежує Server Address 255 UTF-16 code units.
const maxServerAddressLen = 512

// Handshake — розібраний перший пакет з'єднання.
type Handshake struct {
	ProtocolVersion int64
	ServerAddress   string
	ServerPort      uint16
	NextState       int64

	Raw []byte
}

// Address — повна P2P-адреса.
func (h Handshake) Address(playSuffix string) (string, error) {
	addr := h.ServerAddress
	if i := strings.IndexByte(addr, 0); i >= 0 {
		addr = addr[:i]
	}
	addr = strings.ToLower(strings.TrimSpace(addr))
	if i := strings.LastIndex(addr, ":"); i > 0 && !strings.Contains(addr[i:], ".") {
		addr = addr[:i]
	}
	suffix := "." + strings.ToLower(strings.TrimPrefix(playSuffix, "."))
	if !strings.HasSuffix(addr, suffix) {
		return "", fmt.Errorf("p2p: адреса %q не належить до %s", h.ServerAddress, playSuffix)
	}
	subdomain := strings.TrimSuffix(addr, suffix)
	if subdomain == "" || strings.Contains(subdomain, ".") {
		return "", fmt.Errorf("p2p: не вдалося витягти адресу з %q", h.ServerAddress)
	}
	return subdomain, nil
}

// ReadHandshake читає перший пакет із з'єднання і розбирає його як Minecraft Handshake.
func ReadHandshake(r *bufio.Reader) (Handshake, error) {
	frameLen, lenBytes, err := readVarintCounted(r)
	if err != nil {
		return Handshake{}, fmt.Errorf("p2p: читання довжини пакета: %w", err)
	}
	if frameLen <= 0 || frameLen > maxHandshakeFrame {
		return Handshake{}, ErrNotHandshake
	}

	body := make([]byte, frameLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return Handshake{}, fmt.Errorf("p2p: читання тіла пакета: %w", err)
	}

	raw := make([]byte, 0, len(lenBytes)+len(body))
	raw = append(raw, lenBytes...)
	raw = append(raw, body...)

	br := bufio.NewReader(newByteReader(body))
	packetID, err := readVarint(br)
	if err != nil || packetID != 0x00 {
		return Handshake{}, ErrNotHandshake
	}
	protocolVersion, err := readVarint(br)
	if err != nil {
		return Handshake{}, ErrNotHandshake
	}
	addrLen, err := readVarint(br)
	if err != nil || addrLen < 0 || addrLen > maxServerAddressLen {
		return Handshake{}, ErrNotHandshake
	}
	addrBytes := make([]byte, addrLen)
	if _, err := io.ReadFull(br, addrBytes); err != nil {
		return Handshake{}, ErrNotHandshake
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(br, portBuf[:]); err != nil {
		return Handshake{}, ErrNotHandshake
	}
	nextState, err := readVarint(br)
	if err != nil || (nextState != 1 && nextState != 2) {
		return Handshake{}, ErrNotHandshake
	}

	return Handshake{
		ProtocolVersion: protocolVersion,
		ServerAddress:   string(addrBytes),
		ServerPort:      binary.BigEndian.Uint16(portBuf[:]),
		NextState:       nextState,
		Raw:             raw,
	}, nil
}

func readVarint(r *bufio.Reader) (int64, error) {
	var val uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		val |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int64(int32(val)), nil
		}
	}
	return 0, fmt.Errorf("p2p: varint завеликий")
}

func readVarintCounted(r *bufio.Reader) (int64, []byte, error) {
	var val uint32
	var raw []byte
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		raw = append(raw, b)
		val |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int64(int32(val)), raw, nil
		}
	}
	return 0, nil, fmt.Errorf("p2p: varint завеликий")
}

// byteReader — мінімальна io.Reader-обгортка над []byte.
type byteReader struct {
	b   []byte
	pos int
}

func newByteReader(b []byte) *byteReader { return &byteReader{b: b} }

func (r *byteReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.b) {
		return 0, io.EOF
	}
	n := copy(p, r.b[r.pos:])
	r.pos += n
	return n, nil
}
