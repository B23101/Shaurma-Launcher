package worldedit

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/nbt"
)

// Node — вузол дерева NBT для показу.
type Node struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value,omitempty"`
	Count int    `json:"count,omitempty"`
	// Elem — тип елементів списку.
	Elem string `json:"elem,omitempty"`
}

var tagNames = [...]string{"end", "byte", "short", "int", "long", "float", "double", "byte[]", "string", "list", "compound", "int[]", "long[]"}

func tagByName(s string) byte {
	for i, n := range tagNames {
		if i > 0 && n == s {
			return byte(i)
		}
	}
	return 0
}

func nodeOf(name string, v any) Node {
	n := Node{Name: nbt.String(name).UTF8(), Type: tagNames[nbt.TypeOf(v)]}
	switch x := v.(type) {
	case *nbt.Compound:
		n.Count = len(x.Entries)
	case *nbt.List:
		n.Count, n.Elem = len(x.Items), tagNames[x.Elem]
	default:
		n.Value = format(v)
	}
	return n
}

func format(v any) string {
	join := func(n int, at func(int) int64) string {
		s := make([]string, n)
		for i := range s {
			s[i] = itoa(at(i))
		}
		return strings.Join(s, ", ")
	}
	switch x := v.(type) {
	case nbt.String:
		return x.UTF8()
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case []byte:
		return join(len(x), func(i int) int64 { return int64(int8(x[i])) })
	case []int32:
		return join(len(x), func(i int) int64 { return int64(x[i]) })
	case []int64:
		return join(len(x), func(i int) int64 { return x[i] })
	}
	n, _ := nbt.ToInt(v)
	return itoa(n)
}

func parse(tag byte, s string) (any, error) {
	bad := errors.New("це значення не підходить до типу " + tagNames[tag])
	t := strings.TrimSpace(s)
	integer := func(bits int) (int64, error) {
		n, err := strconv.ParseInt(t, 10, bits)
		if err != nil {
			return 0, bad
		}
		return n, nil
	}
	parts := func(bits int) ([]int64, error) {
		if t == "" {
			return nil, nil
		}
		f := strings.Split(t, ",")
		out := make([]int64, len(f))
		for i, p := range f {
			n, err := strconv.ParseInt(strings.TrimSpace(p), 10, bits)
			if err != nil {
				return nil, bad
			}
			out[i] = n
		}
		return out, nil
	}
	switch tag {
	case nbt.TagByte:
		n, err := integer(8)
		return int8(n), err
	case nbt.TagShort:
		n, err := integer(16)
		return int16(n), err
	case nbt.TagInt:
		n, err := integer(32)
		return int32(n), err
	case nbt.TagLong:
		return integer(64)
	case nbt.TagFloat:
		n, err := strconv.ParseFloat(t, 32)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, bad
		}
		return float32(n), nil
	case nbt.TagDouble:
		n, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, bad
		}
		return n, nil
	case nbt.TagString:
		v := nbt.FromUTF8(s)
		if len(v) > math.MaxUint16 {
			return nil, errors.New("текст задовгий")
		}
		return v, nil
	case nbt.TagByteArray:
		p, err := parts(8)
		out := make([]byte, len(p))
		for i, n := range p {
			out[i] = byte(n)
		}
		return out, err
	case nbt.TagIntArray:
		p, err := parts(32)
		out := make([]int32, len(p))
		for i, n := range p {
			out[i] = int32(n)
		}
		return out, err
	case nbt.TagLongArray:
		p, err := parts(64)
		return append([]int64{}, p...), err
	case nbt.TagCompound:
		return &nbt.Compound{}, nil
	case nbt.TagList:
		return &nbt.List{}, nil
	}
	return nil, bad
}

var errPath = errors.New("такого поля вже немає")

// find повертає значення за шляхом; у списку назва — номер.
func (d *Doc) find(path []string) (any, error) {
	var cur any = d.Root.Compound
	for _, p := range path {
		switch x := cur.(type) {
		case *nbt.Compound:
			if cur = x.Get(string(nbt.FromUTF8(p))); cur == nil {
				return nil, errPath
			}
		case *nbt.List:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x.Items) {
				return nil, errPath
			}
			cur = x.Items[i]
		default:
			return nil, errPath
		}
	}
	return cur, nil
}

// Children — вкладені поля, починаючи з offset.
func (d *Doc) Children(path []string, offset, limit int) ([]Node, error) {
	v, err := d.find(path)
	if err != nil {
		return nil, err
	}
	out := []Node{}
	switch x := v.(type) {
	case *nbt.Compound:
		for i := max(offset, 0); i < len(x.Entries) && len(out) < limit; i++ {
			out = append(out, nodeOf(x.Entries[i].Name, x.Entries[i].Value))
		}
	case *nbt.List:
		for i := max(offset, 0); i < len(x.Items) && len(out) < limit; i++ {
			out = append(out, nodeOf(strconv.Itoa(i), x.Items[i]))
		}
	}
	return out, nil
}

// Set змінює значення; тип поля лишається тим самим.
func (d *Doc) Set(path []string, value string) (Node, error) {
	if len(path) == 0 {
		return Node{}, errPath
	}
	old, err := d.find(path)
	if err != nil {
		return Node{}, err
	}
	tag := nbt.TypeOf(old)
	if tag == nbt.TagCompound || tag == nbt.TagList {
		return Node{}, errors.New("змініть поля всередині")
	}
	v, err := parse(tag, value)
	if err != nil {
		return Node{}, err
	}
	parent, _ := d.find(path[:len(path)-1])
	name := path[len(path)-1]
	switch x := parent.(type) {
	case *nbt.Compound:
		x.Set(string(nbt.FromUTF8(name)), v)
	case *nbt.List:
		i, _ := strconv.Atoi(name)
		x.Items[i] = v
	}
	return nodeOf(string(nbt.FromUTF8(name)), v), nil
}

// Remove прибирає поле або елемент списку.
func (d *Doc) Remove(path []string) error {
	if _, err := d.find(path); err != nil || len(path) == 0 {
		return errPath
	}
	parent, _ := d.find(path[:len(path)-1])
	name := path[len(path)-1]
	switch x := parent.(type) {
	case *nbt.Compound:
		x.Delete(string(nbt.FromUTF8(name)))
	case *nbt.List:
		i, _ := strconv.Atoi(name)
		x.Items = append(x.Items[:i:i], x.Items[i+1:]...)
	}
	return nil
}

// Add додає поле. У списку тип задає сам список.
func (d *Doc) Add(path []string, name, typ, value string) error {
	parent, err := d.find(path)
	if err != nil {
		return err
	}
	switch x := parent.(type) {
	case *nbt.Compound:
		key := string(nbt.FromUTF8(name))
		if name == "" || len(key) > math.MaxUint16 {
			return errors.New("вкажіть назву поля")
		}
		if x.Has(key) {
			return errors.New("поле з такою назвою вже є")
		}
		v, err := parse(tagByName(typ), value)
		if err != nil {
			return err
		}
		x.Set(key, v)
	case *nbt.List:
		tag := x.Elem
		if tag == nbt.TagEnd {
			tag = tagByName(typ)
		}
		v, err := parse(tag, value)
		if err != nil {
			return err
		}
		x.Elem = tag
		x.Items = append(x.Items, v)
	default:
		return errPath
	}
	return nil
}
