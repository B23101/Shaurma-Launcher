package worldedit

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"

	"github.com/klauspost/compress/zstd"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/blockinfo"
)

// ChunkCache — намальовані чанки регіону. Гра переписує весь файл регіону, навіть коли змінився один чанк, тому
// кожен звіряється окремо й перемальовується, лише якщо змінився він сам або вигляд його блоків.
type ChunkCache struct {
	chunks map[int]*drawnChunk
}

type drawnChunk struct {
	sum        [8]byte // відбиток записаного у файлі
	col        *column // nil — чанк ще не згенеровано
	structures []Structure
	looks      map[string]uint64 // блок -> вигляд, з яким його намальовано
}

func chunkSum(c *anvil.Chunk) (out [8]byte) {
	h := sha256.New()
	h.Write([]byte{c.Comp})
	h.Write(c.Data)
	copy(out[:], h.Sum(nil))
	return out
}

func lookCode(cat *blockinfo.Catalog, name string) uint64 {
	c, known := cellOf(cat, name)
	code := uint64(c.look.RGB) | uint64(c.look.Tint)<<32
	for i, b := range []bool{c.air, c.water, c.look.Thin, known} {
		if b {
			code |= 1 << (40 + i)
		}
	}
	return code
}

// fresh — чи можна взяти намальоване раніше.
func (d *drawnChunk) fresh(sum [8]byte, cat *blockinfo.Catalog) bool {
	if d == nil || d.sum != sum {
		return false
	}
	for name, code := range d.looks {
		if lookCode(cat, name) != code {
			return false
		}
	}
	return true
}

// names — усі блоки кешу: їхній вигляд готується одним проходом.
func (c *ChunkCache) names() []string {
	seen := map[string]bool{}
	if c != nil {
		for _, d := range c.chunks {
			for n := range d.looks {
				seen[n] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	return out
}

type cacheHead struct {
	Names  []string     `json:"names"`
	Chunks []cacheChunk `json:"chunks"`
}

type cacheChunk struct {
	I          int         `json:"i"`
	Sum        []byte      `json:"s"`
	Drawn      bool        `json:"d,omitempty"`
	Structures []Structure `json:"st,omitempty"`
	Looks      []uint64    `json:"l,omitempty"` // пари: номер назви, вигляд
}

const columnBytes = 256 * 6

var errCache = errors.New("пошкоджений кеш карти")

// Encode — вміст для файлу кешу.
func (c *ChunkCache) Encode() ([]byte, error) {
	head := cacheHead{}
	at := map[string]uint64{}
	var body []byte
	order := make([]int, 0, len(c.chunks))
	for i := range c.chunks {
		order = append(order, i)
	}
	slices.Sort(order)
	for _, i := range order {
		d := c.chunks[i]
		e := cacheChunk{I: i, Sum: d.sum[:], Drawn: d.col != nil, Structures: d.structures}
		for name, code := range d.looks {
			n, ok := at[name]
			if !ok {
				n = uint64(len(head.Names))
				at[name] = n
				head.Names = append(head.Names, name)
			}
			e.Looks = append(e.Looks, n, code)
		}
		head.Chunks = append(head.Chunks, e)
		if d.col != nil {
			for k := range 256 {
				body = binary.LittleEndian.AppendUint32(body, d.col.rgb[k])
				body = binary.LittleEndian.AppendUint16(body, uint16(d.col.height[k]))
			}
		}
	}
	top, err := json.Marshal(head)
	if err != nil {
		return nil, err
	}
	raw := append(binary.LittleEndian.AppendUint32(nil, uint32(len(top))), top...)
	w, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return nil, err
	}
	defer w.Close()
	return w.EncodeAll(append(raw, body...), nil), nil
}

// DecodeChunkCache читає файл кешу.
func DecodeChunkCache(data []byte) (*ChunkCache, error) {
	r, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	raw, err := r.DecodeAll(data, nil)
	if err != nil || len(raw) < 4 {
		return nil, errCache
	}
	n := int(binary.LittleEndian.Uint32(raw))
	if n > len(raw)-4 {
		return nil, errCache
	}
	var head cacheHead
	if err := json.NewDecoder(bytes.NewReader(raw[4 : 4+n])).Decode(&head); err != nil {
		return nil, errCache
	}
	body := raw[4+n:]
	c := &ChunkCache{chunks: map[int]*drawnChunk{}}
	for _, e := range head.Chunks {
		if e.I < 0 || e.I >= 1024 || len(e.Sum) != 8 || len(e.Looks)%2 != 0 {
			return nil, errCache
		}
		d := &drawnChunk{structures: e.Structures, looks: make(map[string]uint64, len(e.Looks)/2)}
		copy(d.sum[:], e.Sum)
		for k := 0; k < len(e.Looks); k += 2 {
			if e.Looks[k] >= uint64(len(head.Names)) {
				return nil, errCache
			}
			d.looks[head.Names[e.Looks[k]]] = e.Looks[k+1]
		}
		if e.Drawn {
			if len(body) < columnBytes {
				return nil, errCache
			}
			d.col = &column{ok: true}
			for k := range 256 {
				d.col.rgb[k] = binary.LittleEndian.Uint32(body[k*6:])
				d.col.height[k] = int16(binary.LittleEndian.Uint16(body[k*6+4:]))
			}
			body = body[columnBytes:]
		}
		c.chunks[e.I] = d
	}
	return c, nil
}
