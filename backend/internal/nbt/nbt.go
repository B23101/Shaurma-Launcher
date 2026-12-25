// Package nbt читає і пише NBT без втрат: порядок полів, типи чисел і рядки (modified UTF-8) зберігаються
// байт у байт, тому перезаписаний файл відрізняється від оригіналу лише тим, що змінили навмисно.
package nbt

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"unicode/utf16"
	"unicode/utf8"
)

// Типи тегів.
const (
	TagEnd byte = iota
	TagByte
	TagShort
	TagInt
	TagLong
	TagFloat
	TagDouble
	TagByteArray
	TagString
	TagList
	TagCompound
	TagIntArray
	TagLongArray
)

const maxDepth = 512

// ErrCorrupt — дані обірвані або не є NBT.
var ErrCorrupt = errors.New("дані NBT пошкоджені")

// String — рядок у modified UTF-8, як він лежить у файлі.
type String string

// Entry — поле Compound. Value: int8, int16, int32, int64, float32, float64, []byte, String, *List,
// *Compound, []int32, []int64.
type Entry struct {
	Name  string // modified UTF-8
	Value any
}

// Compound — поля в порядку файлу.
type Compound struct{ Entries []Entry }

// List — список значень одного типу.
type List struct {
	Elem  byte
	Items []any
}

// Root — кореневий Compound з іменем (зазвичай порожнім).
type Root struct {
	Name string
	*Compound
}

// TypeOf — тип тегу значення (TagEnd — невідомий тип).
func TypeOf(v any) byte {
	switch v.(type) {
	case int8:
		return TagByte
	case int16:
		return TagShort
	case int32:
		return TagInt
	case int64:
		return TagLong
	case float32:
		return TagFloat
	case float64:
		return TagDouble
	case []byte:
		return TagByteArray
	case String:
		return TagString
	case *List:
		return TagList
	case *Compound:
		return TagCompound
	case []int32:
		return TagIntArray
	case []int64:
		return TagLongArray
	}
	return TagEnd
}

// Get — значення поля або nil.
func (c *Compound) Get(name string) any {
	if c == nil {
		return nil
	}
	for i := range c.Entries {
		if c.Entries[i].Name == name {
			return c.Entries[i].Value
		}
	}
	return nil
}

// Has — чи є поле.
func (c *Compound) Has(name string) bool { return c.Get(name) != nil }

// Set замінює поле на місці або додає в кінець.
func (c *Compound) Set(name string, v any) {
	for i := range c.Entries {
		if c.Entries[i].Name == name {
			c.Entries[i].Value = v
			return
		}
	}
	c.Entries = append(c.Entries, Entry{name, v})
}

// Delete прибирає поле.
func (c *Compound) Delete(names ...string) {
	if c == nil {
		return
	}
	out := c.Entries[:0]
next:
	for _, e := range c.Entries {
		for _, n := range names {
			if e.Name == n {
				continue next
			}
		}
		out = append(out, e)
	}
	c.Entries = out
}

// Compound — вкладений Compound або nil.
func (c *Compound) Compound(name string) *Compound {
	v, _ := c.Get(name).(*Compound)
	return v
}

// List — вкладений список або nil.
func (c *Compound) List(name string) *List {
	v, _ := c.Get(name).(*List)
	return v
}

// Str — рядок у UTF-8 або "".
func (c *Compound) Str(name string) string {
	v, _ := c.Get(name).(String)
	return v.UTF8()
}

// Int — будь-яке ціле поле; ok=false, якщо поля немає або воно не ціле.
func (c *Compound) Int(name string) (int64, bool) { return ToInt(c.Get(name)) }

// ToInt — ціле значення тегу.
func ToInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

// Compounds — елементи списку, що є Compound.
func (l *List) Compounds() []*Compound {
	if l == nil {
		return nil
	}
	out := make([]*Compound, 0, len(l.Items))
	for _, it := range l.Items {
		if c, ok := it.(*Compound); ok {
			out = append(out, c)
		}
	}
	return out
}

type decoder struct {
	b    []byte
	p    int
	skip map[string]bool
}

func (d *decoder) need(n int) error {
	if n < 0 || n > len(d.b)-d.p {
		return ErrCorrupt
	}
	return nil
}

func (d *decoder) str() (string, error) {
	if err := d.need(2); err != nil {
		return "", err
	}
	n := int(binary.BigEndian.Uint16(d.b[d.p:]))
	d.p += 2
	if err := d.need(n); err != nil {
		return "", err
	}
	s := string(d.b[d.p : d.p+n])
	d.p += n
	return s, nil
}

func (d *decoder) length(size int) (int, error) {
	if err := d.need(4); err != nil {
		return 0, err
	}
	n := int(int32(binary.BigEndian.Uint32(d.b[d.p:])))
	d.p += 4
	if n < 0 || size > 0 && n > (len(d.b)-d.p)/size {
		return 0, ErrCorrupt
	}
	return n, nil
}

var fixedSize = [...]int{TagByte: 1, TagShort: 2, TagInt: 4, TagLong: 8, TagFloat: 4, TagDouble: 8}

func (d *decoder) value(tag byte, depth int) (any, error) {
	if depth > maxDepth {
		return nil, ErrCorrupt
	}
	if tag >= TagByte && tag <= TagDouble {
		n := fixedSize[tag]
		if err := d.need(n); err != nil {
			return nil, err
		}
		b := d.b[d.p : d.p+n]
		d.p += n
		switch tag {
		case TagByte:
			return int8(b[0]), nil
		case TagShort:
			return int16(binary.BigEndian.Uint16(b)), nil
		case TagInt:
			return int32(binary.BigEndian.Uint32(b)), nil
		case TagLong:
			return int64(binary.BigEndian.Uint64(b)), nil
		case TagFloat:
			return math.Float32frombits(binary.BigEndian.Uint32(b)), nil
		default:
			return math.Float64frombits(binary.BigEndian.Uint64(b)), nil
		}
	}
	switch tag {
	case TagString:
		s, err := d.str()
		return String(s), err
	case TagByteArray:
		n, err := d.length(1)
		if err != nil {
			return nil, err
		}
		out := append([]byte{}, d.b[d.p:d.p+n]...)
		d.p += n
		return out, nil
	case TagIntArray:
		n, err := d.length(4)
		if err != nil {
			return nil, err
		}
		out := make([]int32, n)
		for i := range out {
			out[i] = int32(binary.BigEndian.Uint32(d.b[d.p:]))
			d.p += 4
		}
		return out, nil
	case TagLongArray:
		n, err := d.length(8)
		if err != nil {
			return nil, err
		}
		out := make([]int64, n)
		for i := range out {
			out[i] = int64(binary.BigEndian.Uint64(d.b[d.p:]))
			d.p += 8
		}
		return out, nil
	case TagList:
		if err := d.need(1); err != nil {
			return nil, err
		}
		elem := d.b[d.p]
		d.p++
		n, err := d.length(0)
		if err != nil {
			return nil, err
		}
		if elem > TagLongArray || elem == TagEnd && n > 0 {
			return nil, ErrCorrupt
		}
		// Кожен елемент займає щонайменше байт: заявлена довжина не може перевищити залишок.
		if n > len(d.b)-d.p {
			return nil, ErrCorrupt
		}
		l := &List{Elem: elem, Items: make([]any, n)}
		for i := range l.Items {
			if l.Items[i], err = d.value(elem, depth+1); err != nil {
				return nil, err
			}
		}
		return l, nil
	case TagCompound:
		c := &Compound{}
		for {
			if err := d.need(1); err != nil {
				return nil, err
			}
			t := d.b[d.p]
			d.p++
			if t == TagEnd {
				return c, nil
			}
			name, err := d.str()
			if err != nil {
				return nil, err
			}
			if d.skip[name] {
				if err := d.pass(t, depth+1); err != nil {
					return nil, err
				}
				continue
			}
			v, err := d.value(t, depth+1)
			if err != nil {
				return nil, err
			}
			c.Entries = append(c.Entries, Entry{name, v})
		}
	}
	return nil, ErrCorrupt
}

// pass пропускає значення, не створюючи об'єктів.
func (d *decoder) pass(tag byte, depth int) error {
	if depth > maxDepth {
		return ErrCorrupt
	}
	if tag >= TagByte && tag <= TagDouble {
		n := fixedSize[tag]
		if err := d.need(n); err != nil {
			return err
		}
		d.p += n
		return nil
	}
	switch tag {
	case TagString:
		_, err := d.str()
		return err
	case TagByteArray, TagIntArray, TagLongArray:
		size := map[byte]int{TagByteArray: 1, TagIntArray: 4, TagLongArray: 8}[tag]
		n, err := d.length(size)
		d.p += n * size
		return err
	case TagList:
		if err := d.need(1); err != nil {
			return err
		}
		elem := d.b[d.p]
		d.p++
		n, err := d.length(0)
		if err != nil || elem > TagLongArray || elem == TagEnd && n > 0 || n > len(d.b)-d.p {
			return ErrCorrupt
		}
		for range n {
			if err := d.pass(elem, depth+1); err != nil {
				return err
			}
		}
		return nil
	case TagCompound:
		for {
			if err := d.need(1); err != nil {
				return err
			}
			t := d.b[d.p]
			d.p++
			if t == TagEnd {
				return nil
			}
			if _, err := d.str(); err != nil {
				return err
			}
			if err := d.pass(t, depth+1); err != nil {
				return err
			}
		}
	}
	return ErrCorrupt
}

// Decode розбирає нестиснений NBT з кореневим Compound. Зайві байти в кінці — помилка: перезапис їх загубив би.
func Decode(b []byte) (*Root, error) {
	root, rest, err := decode(b, nil)
	if err == nil && rest != 0 {
		return nil, ErrCorrupt
	}
	return root, err
}

// DecodeView — розбір лише для перегляду: поля з skip пропускаються на будь-якій глибині.
func DecodeView(b []byte, skip map[string]bool) (*Root, error) {
	root, _, err := decode(b, skip)
	return root, err
}

func decode(b []byte, skip map[string]bool) (*Root, int, error) {
	d := &decoder{b: b, skip: skip}
	if len(b) < 4 || b[0] != TagCompound {
		return nil, 0, ErrCorrupt
	}
	d.p = 1
	name, err := d.str()
	if err != nil {
		return nil, 0, err
	}
	v, err := d.value(TagCompound, 0)
	if err != nil {
		return nil, 0, err
	}
	return &Root{Name: name, Compound: v.(*Compound)}, len(b) - d.p, nil
}

type encoder struct {
	b   []byte
	err error
}

func (e *encoder) str(s string) {
	if len(s) > math.MaxUint16 {
		e.err = fmt.Errorf("рядок задовгий: %d байтів", len(s))
		return
	}
	e.b = binary.BigEndian.AppendUint16(e.b, uint16(len(s)))
	e.b = append(e.b, s...)
}

func (e *encoder) value(v any) {
	switch n := v.(type) {
	case int8:
		e.b = append(e.b, byte(n))
	case int16:
		e.b = binary.BigEndian.AppendUint16(e.b, uint16(n))
	case int32:
		e.b = binary.BigEndian.AppendUint32(e.b, uint32(n))
	case int64:
		e.b = binary.BigEndian.AppendUint64(e.b, uint64(n))
	case float32:
		e.b = binary.BigEndian.AppendUint32(e.b, math.Float32bits(n))
	case float64:
		e.b = binary.BigEndian.AppendUint64(e.b, math.Float64bits(n))
	case String:
		e.str(string(n))
	case []byte:
		e.b = binary.BigEndian.AppendUint32(e.b, uint32(len(n)))
		e.b = append(e.b, n...)
	case []int32:
		e.b = binary.BigEndian.AppendUint32(e.b, uint32(len(n)))
		for _, x := range n {
			e.b = binary.BigEndian.AppendUint32(e.b, uint32(x))
		}
	case []int64:
		e.b = binary.BigEndian.AppendUint32(e.b, uint32(len(n)))
		for _, x := range n {
			e.b = binary.BigEndian.AppendUint64(e.b, uint64(x))
		}
	case *List:
		e.b = append(e.b, n.Elem)
		e.b = binary.BigEndian.AppendUint32(e.b, uint32(len(n.Items)))
		for _, it := range n.Items {
			if TypeOf(it) != n.Elem {
				e.err = errors.New("у списку NBT значення різних типів")
				return
			}
			e.value(it)
		}
	case *Compound:
		for _, x := range n.Entries {
			t := TypeOf(x.Value)
			if t == TagEnd {
				e.err = fmt.Errorf("невідомий тип NBT: %T", x.Value)
				return
			}
			e.b = append(e.b, t)
			e.str(x.Name)
			e.value(x.Value)
		}
		e.b = append(e.b, TagEnd)
	default:
		e.err = fmt.Errorf("невідомий тип NBT: %T", v)
	}
}

// Encode — нестиснений NBT.
func Encode(r *Root) ([]byte, error) {
	e := &encoder{b: make([]byte, 0, 1<<16)}
	e.b = append(e.b, TagCompound)
	e.str(r.Name)
	e.value(r.Compound)
	return e.b, e.err
}

// Стиснення файлу.
const (
	RawFile = iota
	GzipFile
	ZlibFile
)

const maxFile = 512 << 20

// Inflate розпаковує файл NBT і повертає вид стиснення.
func Inflate(b []byte) ([]byte, int, error) {
	kind := RawFile
	var r io.Reader
	var err error
	switch {
	case len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b:
		kind = GzipFile
		r, err = gzip.NewReader(bytes.NewReader(b))
	case len(b) > 2 && b[0] == 0x78:
		kind = ZlibFile
		r, err = zlib.NewReader(bytes.NewReader(b))
	default:
		return b, kind, nil
	}
	if err != nil {
		return nil, kind, ErrCorrupt
	}
	out, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil || len(out) > maxFile {
		return nil, kind, ErrCorrupt
	}
	return out, kind, nil
}

// Deflate стискає так само, як був стиснений файл.
func Deflate(b []byte, kind int) ([]byte, error) {
	var buf bytes.Buffer
	var w io.WriteCloser
	switch kind {
	case GzipFile:
		w = gzip.NewWriter(&buf)
	case ZlibFile:
		w = zlib.NewWriter(&buf)
	default:
		return b, nil
	}
	if _, err := w.Write(b); err != nil {
		return nil, err
	}
	err := w.Close()
	return buf.Bytes(), err
}

// ReadFile розбирає .dat будь-якого стиснення.
func ReadFile(b []byte) (*Root, int, error) {
	raw, kind, err := Inflate(b)
	if err != nil {
		return nil, kind, err
	}
	root, err := Decode(raw)
	return root, kind, err
}

// WriteFile кодує .dat і перевіряє результат: зіпсовані дані не мають дійти до диска.
func WriteFile(r *Root, kind int) ([]byte, error) {
	raw, err := Encode(r)
	if err != nil {
		return nil, err
	}
	out, err := Deflate(raw, kind)
	if err != nil {
		return nil, err
	}
	back, _, err := Inflate(out)
	if err != nil || !bytes.Equal(back, raw) {
		return nil, errors.New("перевірка записаних даних не пройшла")
	}
	if _, err := Decode(back); err != nil {
		return nil, err
	}
	return out, nil
}

// UTF8 перекладає modified UTF-8 у звичайний.
func (s String) UTF8() string {
	if utf8.ValidString(string(s)) && !bytes.Contains([]byte(s), []byte{0xC0, 0x80}) {
		return string(s)
	}
	units := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		b := s[i]
		switch {
		case b < 0x80:
			units = append(units, uint16(b))
			i++
		case b&0xE0 == 0xC0 && i+1 < len(s):
			units = append(units, uint16(b&0x1F)<<6|uint16(s[i+1]&0x3F))
			i += 2
		case b&0xF0 == 0xE0 && i+2 < len(s):
			units = append(units, uint16(b&0x0F)<<12|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F))
			i += 3
		default:
			units = append(units, 0xFFFD)
			i++
		}
	}
	return string(utf16.Decode(units))
}

// FromUTF8 перекладає рядок у modified UTF-8, який читає Java.
func FromUTF8(s string) String {
	plain := true
	for _, r := range s {
		if r == 0 || r > 0xFFFF {
			plain = false
			break
		}
	}
	if plain {
		return String(s)
	}
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		switch {
		case u != 0 && u < 0x80:
			b = append(b, byte(u))
		case u < 0x800:
			b = append(b, 0xC0|byte(u>>6), 0x80|byte(u&0x3F))
		default:
			b = append(b, 0xE0|byte(u>>12), 0x80|byte(u>>6&0x3F), 0x80|byte(u&0x3F))
		}
	}
	return String(b)
}
