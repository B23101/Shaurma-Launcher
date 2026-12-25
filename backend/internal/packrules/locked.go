package packrules

import "slices"

// OffFileName — правила, які гравець вимкнув у себе; оновлення збірки цей файл не чіпає.
const OffFileName = "pack-rules-off.json"

// Locked — правило, що діє при кожному запуску: force повертає значення, remove знову прибирає рядок.
type Locked struct {
	ID    string `json:"id"`
	File  string `json:"file"`
	Key   string `json:"key,omitempty"` // порожній = файл цілком
	Value string `json:"value,omitempty"`
	Mode  string `json:"mode"`
	Off   bool   `json:"off"`
}

func repeats(mode string) bool { return mode == ModeForce || mode == ModeRemove }

func valueID(v ValueRule) string {
	f := v.File
	if f == "" {
		f = OptionsFile
	}
	return "val:" + f + "|" + v.Key
}

func fileID(f FileRule) string { return "file:" + f.File }

// LockedList — що гравець може вимкнути, з позначками вже вимкненого.
func LockedList(r Rules, off []string) []Locked {
	r = Normalize(r)
	out := []Locked{}
	for _, f := range r.Files {
		if repeats(f.Mode) {
			out = append(out, Locked{ID: fileID(f), File: f.File, Mode: f.Mode, Off: slices.Contains(off, fileID(f))})
		}
	}
	for _, v := range r.Values {
		if !repeats(v.Mode) {
			continue
		}
		file := v.File
		if file == "" {
			file = OptionsFile
		}
		out = append(out, Locked{ID: valueID(v), File: file, Key: v.Key, Value: v.Value, Mode: v.Mode, Off: slices.Contains(off, valueID(v))})
	}
	return out
}

// Without — правила без вимкнених гравцем. Інші режими вимкнути не можна: вони не повторюються.
func Without(r Rules, off []string) Rules {
	r = Normalize(r)
	if len(off) == 0 {
		return r
	}
	r.Values = slices.DeleteFunc(r.Values, func(v ValueRule) bool { return repeats(v.Mode) && slices.Contains(off, valueID(v)) })
	r.Files = slices.DeleteFunc(r.Files, func(f FileRule) bool { return repeats(f.Mode) && slices.Contains(off, fileID(f)) })
	return r
}
