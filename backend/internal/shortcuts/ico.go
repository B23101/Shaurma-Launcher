// Package shortcuts — підтримка ярликів збірок на робочому столі Windows.
package shortcuts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// PNGToICO загортає PNG-дані в ICO-файл, який Windows розуміє як іконку.
func PNGToICO(png []byte) ([]byte, error) {
	if len(png) == 0 {
		return nil, errors.New("PNGToICO: порожні PNG дані")
	}
	if len(png) > 4*1024*1024 {
		return nil, fmt.Errorf("PNGToICO: PNG завеликий (%d байт)", len(png))
	}

	var out bytes.Buffer
	out.Write([]byte{0, 0, 1, 0, 1, 0})

	entry := make([]byte, 16)
	entry[0] = 0
	entry[1] = 0
	entry[2] = 0
	entry[3] = 0
	binary.LittleEndian.PutUint16(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[6:], 32)
	binary.LittleEndian.PutUint32(entry[8:], uint32(len(png)))
	binary.LittleEndian.PutUint32(entry[12:], 22)
	out.Write(entry)
	out.Write(png)

	return out.Bytes(), nil
}
