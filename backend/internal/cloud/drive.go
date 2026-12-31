// Package cloud — копії збірок, серверів і світів на Google Диску гравця: сховище вмісту за SHA-256,
// незмінні пакети для дрібних файлів, знімки з «головами» пристроїв і тристороннє злиття.
package cloud

import (
	"context"
	"errors"
	"io"
	"time"
)

// Object — файл або тека на Диску.
type Object struct {
	ID       string
	Name     string
	Size     int64
	Modified time.Time
}

// Quota — місце на Диску; Limit 0 — без обмеження.
type Quota struct{ Limit, Used int64 }

// Free — вільні байти, -1 — невідомо.
func (q Quota) Free() int64 {
	if q.Limit <= 0 {
		return -1
	}
	return max(q.Limit-q.Used, 0)
}

// Drive — те, що хмарі потрібно від сховища. Реалізації: Google Диск і фейк у тестах.
type Drive interface {
	// List — файли й теки всередині parent.
	List(ctx context.Context, parent string) ([]Object, error)
	// Mkdir створює теку.
	Mkdir(ctx context.Context, parent, name string) (string, error)
	// Upload створює файл (id == "") або замінює вміст наявного.
	Upload(ctx context.Context, parent, name, id string, data io.ReaderAt, size int64) (Object, error)
	// Download читає length байтів з offset (length < 0 — до кінця).
	Download(ctx context.Context, id string, offset, length int64) (io.ReadCloser, error)
	// Trash переносить у кошик Диска.
	Trash(ctx context.Context, id string) error
	// Delete видаляє назавжди, повз кошик.
	Delete(ctx context.Context, id string) error
	Quota(ctx context.Context) (Quota, error)
}

var (
	// ErrQuota — на Диску немає місця.
	ErrQuota = errors.New("на Google Диску не вистачає місця")
	// ErrRevoked — доступ відкликано, треба підключитись знову.
	ErrRevoked = errors.New("доступ до Google Диска відкликано")
	// ErrNotFound — файла на Диску немає.
	ErrNotFound = errors.New("у хмарі цього вже немає")
	// ErrUnpublished — автор прибрав файл із каталогу, а в хмарі зберігалось лише посилання.
	ErrUnpublished = errors.New("автор прибрав цей файл із каталогу")
	// ErrNewerFormat — сховище записав новіший лаунчер.
	ErrNewerFormat = errors.New("оновіть лаунчер: копії записані новішою версією")
)
