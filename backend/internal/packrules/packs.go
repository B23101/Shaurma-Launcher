package packrules

import (
	"encoding/json"
	"slices"
	"strings"
)

const (
	packsKey        = "resourcePacks"
	incompatibleKey = "incompatibleResourcePacks"
)

// enablePacks вмикає ресурспаки збірки поверх тих, які гравець увімкнув сам: його вибір не губиться.
func enablePacks(current, wanted string) string {
	want, ok := packList(wanted)
	if !ok {
		return wanted
	}
	have, _ := packList(current)
	list := slices.DeleteFunc(slices.Clone(have), func(p string) bool { return isFilePack(p) && slices.Contains(want, p) })
	var basic, ours []string // vanilla та ресурси модів лежать унизу, паки збірки — зверху
	for _, p := range want {
		if isFilePack(p) {
			ours = append(ours, p)
		} else if !slices.Contains(list, p) {
			basic = append(basic, p)
		}
	}
	return packText(slices.Concat(basic, list, ours))
}

// allowPacks дозволяє грі тримати увімкненими й паки, зроблені для іншої її версії: інакше вона їх вимкне.
func allowPacks(current, wanted string) string {
	want, _ := packList(wanted)
	list, _ := packList(current)
	for _, p := range want {
		if isFilePack(p) && !slices.Contains(list, p) {
			list = append(list, p)
		}
	}
	return packText(list)
}

func isFilePack(name string) bool { return strings.HasPrefix(name, "file/") }

func packList(text string) ([]string, bool) {
	var list []string
	err := json.Unmarshal([]byte(text), &list)
	return list, err == nil
}

func packText(list []string) string {
	if list == nil {
		list = []string{}
	}
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(list)
	return strings.TrimSpace(b.String())
}
