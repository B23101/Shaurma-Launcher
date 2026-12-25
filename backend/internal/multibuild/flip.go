package multibuild

import "strings"

const offSuffix = ".disabled"

// twin — та сама назва в іншому стані перемикача.
func twin(rel string) string {
	if strings.HasSuffix(rel, offSuffix) {
		return strings.TrimSuffix(rel, offSuffix)
	}
	return rel + offSuffix
}

// flipped — успадковані файли, які варіант перемкнув у себе (вимкнув чи ввімкнув).
// Для плану вони лишаються під назвою основи; повертає «назва основи → назва у варіанті».
func flipped(parent, local map[string]listed, files map[string]Entry) map[string]string {
	out := map[string]string{}
	names := map[string]bool{}
	for p := range parent {
		names[p] = true
	}
	for p := range files {
		names[p] = true
	}
	for p := range names {
		q := twin(p)
		if _, ok := local[p]; ok {
			continue
		}
		f, ok := local[q]
		if !ok {
			continue
		}
		if _, ok := parent[q]; ok {
			delete(files, p) // основа сама перемкнула так само — це не пропажа
			continue
		}
		if _, ok := files[q]; ok {
			continue
		}
		local[p] = f
		delete(local, q)
		out[p] = q
	}
	return out
}
