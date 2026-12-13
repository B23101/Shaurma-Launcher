package shaurmaid

import (
	"errors"
	"testing"
)

type flakyStorage struct {
	fails int
	err   error
	data  []byte
}

func (s *flakyStorage) Put(string, []byte) error { return nil }
func (s *flakyStorage) Delete(string) error      { return nil }
func (s *flakyStorage) Get(string) ([]byte, error) {
	if s.fails > 0 {
		s.fails--
		return nil, s.err
	}
	if s.data == nil {
		return nil, ErrNotFound
	}
	return s.data, nil
}

// Збій читання сховища — це не «акаунта немає»: інакше лаунчер пропонував би створити акаунт, який уже є.
func TestStorageFailureIsNotMissingAccount(t *testing.T) {
	m := &Manager{c: Config{Storage: &flakyStorage{fails: 99, err: errors.New("dpapi: access denied")}}}
	_, err := m.CellState("acc")
	if !errors.Is(err, ErrStorageUnavailable) || errors.Is(err, ErrNoCell) {
		t.Fatalf("очікувалась ErrStorageUnavailable, а не ErrNoCell: %v", err)
	}
	if _, ok := m.Cell("acc"); ok {
		t.Fatal("Cell не має повертати комірку при збої сховища")
	}
}

func TestMissingAccountStillReportsNoCell(t *testing.T) {
	m := &Manager{c: Config{Storage: &flakyStorage{}}}
	if _, err := m.CellState("acc"); !errors.Is(err, ErrNoCell) {
		t.Fatalf("порожнє сховище = ErrNoCell, а не %v", err)
	}
}

func TestTransientStorageErrorIsRetried(t *testing.T) {
	m := &Manager{c: Config{Storage: &flakyStorage{fails: 1, err: errors.New("sharing violation")}}}
	if _, err := m.CellState("acc"); !errors.Is(err, ErrNoCell) {
		t.Fatalf("після разового збою читання має пройти (порожнє сховище → ErrNoCell): %v", err)
	}
}
