package p2p

import (
	"encoding/json"
	"net/http"

	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/outage"
)

const notConfiguredText = "Гру з друзями через інтернет зараз вимкнено на сервері. Це не у вас."

// noAnswerError — лобі не відповіло. Гравець бачить пояснення, а причина лишається для журналу й errors.Is.
type noAnswerError struct {
	code  outage.Code
	cause error
}

func (e *noAnswerError) Error() string { return "p2p: " + e.code.Text() }
func (e *noAnswerError) Unwrap() error { return e.cause }

// lobbyOutage — сервер лобі відповів збоєм (5xx). Його власний текст іде лише в журнал.
func lobbyOutage(resp *http.Response, data []byte, code outage.Code, rid, base string) *LobbyError {
	var reply struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(data, &reply)
	text := code.Text()
	if reply.Error == "p2p_not_configured" {
		text = notConfiguredText
	}
	launchlog.Warn(compLobby, "[%s] ✗ збій сервера: HTTP %d код=%q тіло=%s %s",
		rid, resp.StatusCode, reply.Error, snippet(data, 400), edgeInfo(resp.Header))
	return &LobbyError{Status: resp.StatusCode, Code: reply.Error, Message: text, Text: "p2p: " + text, Base: base,
		Source: classifyFailureSource(resp.StatusCode, resp.Header, reply.Error, "")}
}
