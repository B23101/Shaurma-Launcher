// Package season — чи триває зимове оформлення (дати у форматі «ММ-ДД», включно).
package season

import (
	"fmt"
	"time"
)

const (
	DefaultStart = "12-10"
	DefaultEnd   = "01-07"
)

// Valid перевіряє дату «ММ-ДД»; 29 лютого дозволене.
func Valid(md string) bool {
	_, err := time.Parse("2006-01-02", "2000-"+md)
	return err == nil
}

// Active — чи входить now у проміжок start..end; проміжок може переходити через Новий рік.
func Active(enabled bool, start, end string, now time.Time) bool {
	if !enabled {
		return false
	}
	if !Valid(start) {
		start = DefaultStart
	}
	if !Valid(end) {
		end = DefaultEnd
	}
	today := fmt.Sprintf("%02d-%02d", now.Month(), now.Day())
	if start <= end {
		return today >= start && today <= end
	}
	return today >= start || today <= end
}
