// Package remotehost — віддалене керування серверами друзів.
package remotehost

import (
	"bytes"
	"encoding/json"
	"time"
)

const (
	envVersion = 1
	MaxPlain   = 1200

	tsWindow  = 5 * time.Minute
	replayTTL = 15 * time.Minute
)

// Line — рядок консолі в потоці.
type Line struct {
	ID uint64 `json:"i"`
	T  string `json:"t"`
	L  string `json:"l"`
	X  string `json:"x"`
}

// envelope — вміст E2E-конверта (і команди, і відповіді, і шматка потоку).
type envelope struct {
	V     int    `json:"v"`
	K     string `json:"k"`
	ID    string `json:"id,omitempty"`
	Op    string `json:"op,omitempty"`
	Srv   string `json:"srv,omitempty"`
	SID   string `json:"sid,omitempty"`
	TS    int64  `json:"ts"`
	N     string `json:"n,omitempty"`
	Cmd   string `json:"cmd,omitempty"`
	OK    bool   `json:"ok,omitempty"`
	Code  string `json:"code,omitempty"`
	State string `json:"state,omitempty"`
	Final bool   `json:"final,omitempty"`
	Lines []Line `json:"lines,omitempty"`
	End   bool   `json:"end,omitempty"`
}

func (e envelope) marshal() (string, bool) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(e) != nil {
		return "", false
	}
	b := bytes.TrimRight(buf.Bytes(), "\n")
	if len(b) > MaxPlain {
		return "", false
	}
	return string(b), true
}

func parseEnvelope(plain, kind string) (envelope, bool) {
	var e envelope
	if len(plain) > MaxPlain || json.Unmarshal([]byte(plain), &e) != nil || e.V != envVersion || e.K != kind {
		return e, false
	}
	return e, true
}

func fresh(ts int64, now time.Time) bool {
	d := now.Sub(time.UnixMilli(ts))
	if d < 0 {
		d = -d
	}
	return d <= tsWindow
}
