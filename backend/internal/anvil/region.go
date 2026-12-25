// Package anvil читає і збирає файли регіонів .mca. Незачеплені чанки переносяться стисненими байтами як є.
package anvil

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
)

const (
	sector     = 4096
	headerSize = 2 * sector
	maxChunk   = 256 << 20

	compGzip     = 1
	compZlib     = 2
	compNone     = 3
	compLZ4      = 4
	externalFlag = 0x80
)

// Pos — координати регіону або чанка.
type Pos struct{ X, Z int }

var reRegion = regexp.MustCompile(`^r\.(-?\d{1,7})\.(-?\d{1,7})\.mca$`)

// ParseName — координати регіону з назви файлу.
func ParseName(name string) (Pos, bool) {
	m := reRegion.FindStringSubmatch(name)
	if m == nil {
		return Pos{}, false
	}
	x, _ := strconv.Atoi(m[1])
	z, _ := strconv.Atoi(m[2])
	return Pos{x, z}, true
}

// FileName — назва файлу регіону.
func FileName(p Pos) string { return fmt.Sprintf("r.%d.%d.mca", p.X, p.Z) }

// Index — номер чанка всередині регіону за світовими координатами чанка.
func Index(cx, cz int) int { return (cx & 31) | (cz&31)<<5 }

// RegionOf — регіон чанка.
func RegionOf(cx, cz int) Pos { return Pos{cx >> 5, cz >> 5} }

// ChunkAt — світові координати чанка за номером у регіоні.
func ChunkAt(r Pos, i int) Pos { return Pos{r.X<<5 + i&31, r.Z<<5 + i>>5} }

func externalName(c Pos) string { return fmt.Sprintf("c.%d.%d.mcc", c.X, c.Z) }

// Chunk — стиснені дані чанка.
type Chunk struct {
	Time uint32
	Comp byte // без externalFlag
	Data []byte
}

// Region — вміст файлу регіону.
type Region struct {
	Pos    Pos
	Chunks [1024]*Chunk
	Broken []int // номери чанків, які не читаються
	extern map[int]bool
}

// Header — заголовок регіону: які чанки є.
type Header struct {
	Present [128]byte // біт i — чанк i
	Count   int
	Size    int64
	Mod     int64
}

// ReadHeader читає лише таблицю чанків.
func ReadHeader(path string) (Header, error) {
	var h Header
	f, err := os.Open(path)
	if err != nil {
		return h, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return h, err
	}
	h.Size, h.Mod = st.Size(), st.ModTime().UnixMilli()
	if h.Size < headerSize {
		return h, nil
	}
	buf := make([]byte, sector)
	if _, err := io.ReadFull(f, buf); err != nil {
		return h, err
	}
	for i := range 1024 {
		if binary.BigEndian.Uint32(buf[i*4:]) != 0 {
			h.Present[i/8] |= 1 << (i % 8)
			h.Count++
		}
	}
	return h, nil
}

// Open читає регіон повністю. Відсутній файл — порожній регіон.
func Open(dir string, pos Pos) (*Region, error) {
	r := &Region{Pos: pos, extern: map[int]bool{}}
	b, err := os.ReadFile(filepath.Join(dir, FileName(pos)))
	if errors.Is(err, os.ErrNotExist) || err == nil && len(b) == 0 {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if len(b) < headerSize {
		return nil, fmt.Errorf("файл %s обірваний", FileName(pos))
	}
	for i := range 1024 {
		loc := binary.BigEndian.Uint32(b[i*4:])
		if loc == 0 {
			continue
		}
		c, ext, ok := readChunk(b, loc, filepath.Join(dir, externalName(ChunkAt(pos, i))))
		if !ok {
			r.Broken = append(r.Broken, i)
			continue
		}
		c.Time = binary.BigEndian.Uint32(b[sector+i*4:])
		r.Chunks[i] = c
		if ext {
			r.extern[i] = true
		}
	}
	return r, nil
}

func readChunk(b []byte, loc uint32, external string) (*Chunk, bool, bool) {
	off := int(loc>>8) * sector
	if off < headerSize || off+5 > len(b) {
		return nil, false, false
	}
	n := int(binary.BigEndian.Uint32(b[off:]))
	comp := b[off+4]
	if comp&externalFlag != 0 {
		data, err := os.ReadFile(external)
		if err != nil {
			return nil, true, false
		}
		return &Chunk{Comp: comp &^ externalFlag, Data: data}, true, true
	}
	if n < 1 || n > maxChunk || off+4+n > len(b) {
		return nil, false, false
	}
	return &Chunk{Comp: comp, Data: b[off+5 : off+4+n]}, false, true
}

// Empty — жодного чанка.
func (r *Region) Empty() bool {
	for _, c := range r.Chunks {
		if c != nil {
			return false
		}
	}
	return len(r.Broken) == 0
}

// Files збирає регіон у файли: назва -> вміст; nil — файл треба видалити.
// Регіон із нечитаними чанками не збирається: перезапис стер би те, що ще можна врятувати.
func (r *Region) Files() (map[string][]byte, error) {
	if len(r.Broken) > 0 {
		c := ChunkAt(r.Pos, r.Broken[0])
		return nil, fmt.Errorf("у файлі %s пошкоджено чанків: %d (перший: %d, %d). Спершу видаліть їх або відновіть світ із копії",
			FileName(r.Pos), len(r.Broken), c.X, c.Z)
	}
	out := map[string][]byte{}
	head := make([]byte, headerSize)
	body := []byte{}
	any := false
	for i, c := range r.Chunks {
		ext := externalName(ChunkAt(r.Pos, i))
		if c == nil {
			if r.extern[i] {
				out[ext] = nil
			}
			continue
		}
		any = true
		data, comp := c.Data, c.Comp
		sectors := (len(data) + 5 + sector - 1) / sector
		if sectors > 255 {
			out[ext] = data
			data, comp, sectors = nil, comp|externalFlag, 1
		} else if r.extern[i] {
			out[ext] = nil
		}
		binary.BigEndian.PutUint32(head[i*4:], uint32((headerSize+len(body))/sector)<<8|uint32(sectors))
		binary.BigEndian.PutUint32(head[sector+i*4:], c.Time)
		at := len(body)
		body = append(body, make([]byte, sectors*sector)...)
		binary.BigEndian.PutUint32(body[at:], uint32(len(data)+1))
		body[at+4] = comp
		copy(body[at+5:], data)
	}
	if !any {
		out[FileName(r.Pos)] = nil
		return out, nil
	}
	out[FileName(r.Pos)] = append(head, body...)
	return out, nil
}

// Drop прибирає чанк, зокрема нечитаний.
func (r *Region) Drop(i int) {
	r.Chunks[i] = nil
	left := r.Broken[:0]
	for _, b := range r.Broken {
		if b != i {
			left = append(left, b)
		}
	}
	r.Broken = left
	// Зовнішній файл нечитаного чанка теж має зникнути.
	r.extern[i] = true
}

// Moved — той самий вміст під іншими координатами: зовнішні файли старого місця тут не враховані.
func (r *Region) Moved(to Pos) *Region {
	return &Region{Pos: to, Chunks: r.Chunks, Broken: r.Broken, extern: map[int]bool{}}
}

// AdoptExternal переймає перелік зовнішніх файлів місця, яке регіон займає.
func (r *Region) AdoptExternal(old *Region) {
	for i := range old.extern {
		r.extern[i] = true
	}
}

var zlibReaders sync.Pool

// Raw — розпакований NBT чанка.
func (c *Chunk) Raw() ([]byte, error) {
	switch c.Comp {
	case compZlib:
		zr, _ := zlibReaders.Get().(io.ReadCloser)
		if zr == nil {
			var err error
			if zr, err = zlib.NewReader(bytes.NewReader(c.Data)); err != nil {
				return nil, err
			}
		} else if err := zr.(zlib.Resetter).Reset(bytes.NewReader(c.Data), nil); err != nil {
			return nil, err
		}
		defer zlibReaders.Put(zr)
		return readLimited(zr, len(c.Data)*8)
	case compGzip:
		zr, err := gzip.NewReader(bytes.NewReader(c.Data))
		if err != nil {
			return nil, err
		}
		return readLimited(zr, len(c.Data)*8)
	case compNone:
		return c.Data, nil
	case compLZ4:
		return lz4Stream(c.Data)
	}
	return nil, fmt.Errorf("невідоме стиснення чанка: %d", c.Comp)
}

func readLimited(r io.Reader, hint int) ([]byte, error) {
	buf := bytes.NewBuffer(make([]byte, 0, min(hint, 4<<20)+512))
	n, err := buf.ReadFrom(io.LimitReader(r, maxChunk+1))
	if err == nil && n > maxChunk {
		err = errors.New("чанк завеликий")
	}
	return buf.Bytes(), err
}

// Pack стискає NBT у чанк (zlib читають усі версії гри) і перевіряє, що він читається назад.
func Pack(raw []byte, time uint32) (*Chunk, error) {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	c := &Chunk{Time: time, Comp: compZlib, Data: buf.Bytes()}
	back, err := c.Raw()
	if err != nil || !bytes.Equal(back, raw) {
		return nil, errors.New("перевірка записаного чанка не пройшла")
	}
	return c, nil
}

// lz4Stream розпаковує формат LZ4BlockOutputStream, який пише гра.
func lz4Stream(b []byte) ([]byte, error) {
	bad := errors.New("чанк LZ4 пошкоджено")
	var out []byte
	for len(b) > 0 {
		if len(b) < 21 || string(b[:8]) != "LZ4Block" {
			return nil, bad
		}
		method := b[8] & 0xF0
		packed, size := int(binary.LittleEndian.Uint32(b[9:])), int(binary.LittleEndian.Uint32(b[13:]))
		b = b[21:]
		if packed < 0 || packed > len(b) || size < 0 || len(out)+size > maxChunk {
			return nil, bad
		}
		if size == 0 {
			break
		}
		switch method {
		case 0x10:
			if packed != size {
				return nil, bad
			}
			out = append(out, b[:packed]...)
		case 0x20:
			var ok bool
			if out, ok = lz4Block(out, b[:packed], size); !ok {
				return nil, bad
			}
		default:
			return nil, bad
		}
		b = b[packed:]
	}
	return out, nil
}

func lz4Block(out, src []byte, size int) ([]byte, bool) {
	start := len(out)
	end := start + size
	length := func(n int) (int, bool) {
		if n != 15 {
			return n, true
		}
		for {
			if len(src) == 0 {
				return 0, false
			}
			x := src[0]
			src = src[1:]
			n += int(x)
			if x != 255 {
				return n, n <= size
			}
		}
	}
	for len(src) > 0 {
		token := src[0]
		src = src[1:]
		lit, ok := length(int(token >> 4))
		if !ok || lit > len(src) || len(out)+lit > end {
			return nil, false
		}
		out = append(out, src[:lit]...)
		src = src[lit:]
		if len(src) == 0 {
			break
		}
		if len(src) < 2 {
			return nil, false
		}
		back := int(src[0]) | int(src[1])<<8
		src = src[2:]
		n, ok := length(int(token & 15))
		n += 4
		if !ok || back == 0 || back > len(out)-start || len(out)+n > end {
			return nil, false
		}
		for range n {
			out = append(out, out[len(out)-back])
		}
	}
	return out, len(out) == end
}
