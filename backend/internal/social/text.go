package social

import (
	"encoding/base64"
	"errors"
)

const (
	MaxTextBytes = 1200 // найдовше повідомлення
	maxBodyLen   = 2000 // те саме в полі протоколу
)

// textFormat — назва формату тексту в полі format: body містить base64(UTF-8).
var textFormat = base64.StdEncoding.EncodeToString([]byte("shaurma-plain-v1"))

var (
	ErrTextTooLong    = errors.New("social:text_too_long")
	ErrUnreadableText = errors.New("social:bad_response")
	ErrDeviceRevoked  = errors.New("social:device_revoked")
)

// PackText очищує текст і готує його до відправки.
func PackText(accountID, text string) (body, format string, err error) {
	if !ValidAccountID(accountID) {
		return "", "", ErrBadInput
	}
	clean := CleanMessage(text, MaxTextBytes)
	if clean == "" {
		return "", "", ErrBadInput
	}
	if len(clean) > MaxTextBytes {
		return "", "", ErrTextTooLong
	}
	return base64.StdEncoding.EncodeToString([]byte(clean)), textFormat, nil
}

// ReadText повертає очищений текст отриманого повідомлення.
func ReadText(body, format string) (string, error) {
	if format != textFormat || len(body) > maxBodyLen {
		return "", ErrUnreadableText
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil || len(raw) > MaxTextBytes {
		return "", ErrUnreadableText
	}
	clean := CleanMessage(string(raw), MaxTextBytes)
	if clean == "" {
		return "", ErrUnreadableText
	}
	return clean, nil
}
