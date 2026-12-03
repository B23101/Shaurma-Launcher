package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/launchlog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	aiAgentDefaultPort = 47615
	aiAgentPortSpan    = 20
	aiAgentMaxBody     = 1 << 20
	aiAgentMaxReply    = 60 << 10
	aiAgentProtocol    = "2025-03-26"
)

// aiAgentState — персистентний стан (ai-agent.json у теці даних лаунчера).
type aiAgentState struct {
	Enabled           bool            `json:"enabled"`
	AllowWrite        bool            `json:"allowWrite"`
	Token             string          `json:"token"`
	Perms             map[string]bool `json:"perms,omitempty"`
	Port              int             `json:"port,omitempty"`
	LockSeconds       int             `json:"lockSeconds,omitempty"`
	HideIndicator     bool            `json:"hideIndicator,omitempty"`
	AllowEditUserData bool            `json:"allowEditUserData,omitempty"`
	EditPolicy        string          `json:"editPolicy,omitempty"`
	Ask               map[string]bool `json:"ask,omitempty"`
	AgentNick         string          `json:"agentNick,omitempty"`
	MaxClients        int             `json:"maxClients,omitempty"`
	AgentNicks        []string        `json:"agentNicks,omitempty"`
	NoAgentAutoUpdate bool            `json:"noAgentAutoUpdate,omitempty"`
}

func (s aiAgentState) maxClients() int {
	if s.MaxClients < 1 {
		return 2
	}
	if s.MaxClients > 4 {
		return 4
	}
	return s.MaxClients
}

func (s aiAgentState) editPolicy() string {
	switch s.EditPolicy {
	case "ask", "copy", "original":
		return s.EditPolicy
	}
	if s.AllowEditUserData {
		return "original"
	}
	return "ask"
}

func (s aiAgentState) asks(key string) bool {
	if v, ok := s.Ask[key]; ok {
		return v
	}
	return aiAskDefault[key]
}

func (s aiAgentState) effectiveAsk() map[string]bool {
	out := make(map[string]bool, len(aiAskOrder))
	for _, k := range aiAskOrder {
		out[k] = s.asks(k)
	}
	return out
}

// AIAgentStatus — відповідь для UI налаштувань.
type AIAgentStatus struct {
	Enabled           bool            `json:"enabled"`
	AllowWrite        bool            `json:"allowWrite"`
	Running           bool            `json:"running"`
	Perms             map[string]bool `json:"perms"`
	PermOrder         []string        `json:"permOrder"`
	Port              int             `json:"port"`
	WantedPort        int             `json:"wantedPort"`
	LockSeconds       int             `json:"lockSeconds"`
	ShowIndicator     bool            `json:"showIndicator"`
	ProtectUser       bool            `json:"protectUserData"`
	EditPolicy        string          `json:"editPolicy"`
	Ask               map[string]bool `json:"ask"`
	AskOrder          []string        `json:"askOrder"`
	AgentNick         string          `json:"agentNick"`
	MaxClients        int             `json:"maxClients"`
	AgentAutoUpdate   bool            `json:"agentAutoUpdate"`
	URL               string          `json:"url"`
	Token             string          `json:"token"`
	DisconnectedUntil int64           `json:"disconnectedUntil"`
	ClaudeCodeCmd     string          `json:"claudeCodeCmd"`
	ConfigJSON        string          `json:"configJson"`
	Error             string          `json:"error,omitempty"`
}

// aiKickedUntil — unix мс до якого агента відключено користувачем.
var aiKickedUntil atomic.Int64

// aiDisconnectFor — на скільки відключаємо агента кнопкою «Відключити».
const aiDisconnectFor = 10 * time.Minute

type aiAgentRT struct {
	mu      sync.Mutex
	st      aiAgentState
	loaded  bool
	srv     *http.Server
	ln      net.Listener
	port    int
	lastErr string

	actMu    sync.Mutex
	client   string
	lastSeen time.Time
	current  *AIAgentAction
	recent   []AIAgentAction
}

var aiAgent aiAgentRT

func (a *App) aiAgentStatePath() string { return filepath.Join(a.cfg.Dir(), "ai-agent.json") }

// aiAgentLoad читає стан з диска (мʼютекс rt.mu має тримати викликач).
func (a *App) aiAgentLoad() {
	rt := &aiAgent
	if rt.loaded {
		return
	}
	rt.loaded = true
	if data, err := os.ReadFile(a.aiAgentStatePath()); err == nil {
		_ = json.Unmarshal(data, &rt.st)
	}
	if rt.st.LockSeconds > 0 {
		aiLockSecs.Store(int64(aiLockSecondsClamp(rt.st.LockSeconds)))
	}
}

func (a *App) aiAgentSave() error {
	data, err := json.MarshalIndent(aiAgent.st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(a.aiAgentStatePath(), data, 0o600)
}

func newAIAgentToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// startAIAgentIfEnabled викликається зі ServiceStartup: піднімає сервер, якщо користувач його вмикав.
func (a *App) startAIAgentIfEnabled() {
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	enabled := aiAgent.st.Enabled
	aiAgent.mu.Unlock()
	if enabled {
		if err := a.aiAgentStart(); err != nil {
			launchlog.Component("AIAgent").Warn("не вдалося запустити MCP-сервер: %v", err)
		}
	}
}

// GetAIAgentStatus — стан MCP-сервера, адреса й готові рядки підключення.
func (a *App) GetAIAgentStatus() AIAgentStatus {
	rt := &aiAgent
	rt.mu.Lock()
	defer rt.mu.Unlock()
	a.aiAgentLoad()
	s := AIAgentStatus{Enabled: rt.st.Enabled, AllowWrite: rt.st.anyWrite(), Running: rt.srv != nil, Error: rt.lastErr,
		Perms: rt.st.effectivePerms(), PermOrder: aiPermOrder, WantedPort: rt.st.Port, Port: rt.port,
		LockSeconds: int(aiLockSecs.Load()), ShowIndicator: !rt.st.HideIndicator, ProtectUser: rt.st.editPolicy() != "original", EditPolicy: rt.st.editPolicy(), Ask: rt.st.effectiveAsk(), AskOrder: aiAskOrder,
		AgentNick: rt.st.nickOrDefault(), MaxClients: rt.st.maxClients(), AgentAutoUpdate: !rt.st.NoAgentAutoUpdate}
	if u := aiKickedUntil.Load(); u > time.Now().UnixMilli() {
		s.DisconnectedUntil = u
	}
	if rt.srv != nil && rt.st.Token != "" {
		s.URL = "http://127.0.0.1:" + strconv.Itoa(rt.port) + "/mcp"
		s.Token = rt.st.Token
		s.ClaudeCodeCmd = `claude mcp add --transport http shaurma-launcher ` + s.URL +
			` --header "Authorization: Bearer ` + s.Token + `"`
		cfg := map[string]any{"mcpServers": map[string]any{"shaurma-launcher": map[string]any{
			"type": "http", "url": s.URL,
			"headers": map[string]string{"Authorization": "Bearer " + s.Token},
		}}}
		if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
			s.ConfigJSON = string(b)
		}
	}
	return s
}

// SetAIAgentEnabled вмикає/вимикає локальний MCP-сервер.
func (a *App) SetAIAgentEnabled(enabled bool) (AIAgentStatus, error) {
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.Enabled = enabled
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	if err != nil {
		return a.GetAIAgentStatus(), err
	}
	if enabled {
		err = a.aiAgentStart()
	} else {
		a.aiAgentStop()
	}
	return a.GetAIAgentStatus(), err
}

// SetAIAgentAllowWrite — «головний» перемикач: усі категорії змін увімкнути/вимкнути одразу.
func (a *App) SetAIAgentAllowWrite(allow bool) (AIAgentStatus, error) {
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.AllowWrite = allow
	aiAgent.st.Perms = make(map[string]bool, len(aiPermOrder))
	for _, c := range aiPermOrder {
		aiAgent.st.Perms[c] = allow
	}
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentPermission вмикає/вимикає одну категорію дій агента.
func (a *App) SetAIAgentPermission(category string, allowed bool) (AIAgentStatus, error) {
	known := false
	for _, c := range aiPermOrder {
		known = known || c == category
	}
	if !known {
		return a.GetAIAgentStatus(), fmt.Errorf("невідома категорія прав: %q", category)
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.Perms = aiAgent.st.effectivePerms()
	aiAgent.st.Perms[category] = allowed
	aiAgent.st.AllowWrite = aiAgent.st.anyWrite()
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentPreset застосовує набір прав: readonly | safe | full.
func (a *App) SetAIAgentPreset(preset string) (AIAgentStatus, error) {
	perms, ok := aiPresetPerms(preset)
	if !ok {
		return a.GetAIAgentStatus(), fmt.Errorf("невідомий набір прав: %q", preset)
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.Perms = perms
	aiAgent.st.AllowWrite = aiAgent.st.anyWrite()
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentPort задає порт сервера (0 = авто); працюючий сервер перезапускається.
func (a *App) SetAIAgentPort(port int) (AIAgentStatus, error) {
	if port != 0 && (port < 1024 || port > 65535) {
		return a.GetAIAgentStatus(), fmt.Errorf("порт: 0 (авто) або 1024..65535")
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.Port = port
	running := aiAgent.srv != nil
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	if err == nil && running {
		a.aiAgentStop()
		err = a.aiAgentStart()
	}
	return a.GetAIAgentStatus(), err
}

// SetAIAgentLockSeconds — скільки секунд без дій агента збірка лишається заблокованою.
func (a *App) SetAIAgentLockSeconds(sec int) (AIAgentStatus, error) {
	sec = aiLockSecondsClamp(sec)
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.LockSeconds = sec
	aiLockSecs.Store(int64(sec))
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentProtectUserData — режим захисту: агент питає, чи редагувати оригінал, чи копію.
func (a *App) SetAIAgentProtectUserData(protect bool) (AIAgentStatus, error) {
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.AllowEditUserData = !protect
	if protect {
		aiAgent.st.EditPolicy = "ask"
	} else {
		aiAgent.st.EditPolicy = "original"
	}
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentEditPolicy — що робити з даними користувача: ask | copy | original.
func (a *App) SetAIAgentEditPolicy(policy string) (AIAgentStatus, error) {
	if policy != "ask" && policy != "copy" && policy != "original" {
		return a.GetAIAgentStatus(), fmt.Errorf("політика: ask | copy | original")
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.EditPolicy = policy
	aiAgent.st.AllowEditUserData = policy == "original"
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentAsk вмикає/вимикає «питати перед дією» для однієї категорії.
func (a *App) SetAIAgentAsk(key string, ask bool) (AIAgentStatus, error) {
	if _, ok := aiAskDefault[key]; !ok {
		return a.GetAIAgentStatus(), fmt.Errorf("невідомий пункт: %q", key)
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.Ask = aiAgent.st.effectiveAsk()
	aiAgent.st.Ask[key] = ask
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentMaxClients — скільки клієнтів гри ШІ може запускати одночасно (1..4).
func (a *App) SetAIAgentMaxClients(n int) (AIAgentStatus, error) {
	if n < 1 || n > 4 {
		return a.GetAIAgentStatus(), fmt.Errorf("клієнтів: від 1 до 4")
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.MaxClients = n
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

func (a *App) SetAIAgentAutoUpdate(on bool) (AIAgentStatus, error) {
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.NoAgentAutoUpdate = !on
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// SetAIAgentShowIndicator — показувати плашку агента в куті вікна.
func (a *App) SetAIAgentShowIndicator(show bool) (AIAgentStatus, error) {
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.HideIndicator = !show
	err := a.aiAgentSave()
	aiAgent.mu.Unlock()
	a.emit("aiagent:activity", a.aiAgentActivitySnapshot())
	return a.GetAIAgentStatus(), err
}

// RegenerateAIAgentToken видає новий токен (старий одразу перестає діяти).
func (a *App) RegenerateAIAgentToken() (AIAgentStatus, error) {
	tok, err := newAIAgentToken()
	if err != nil {
		return a.GetAIAgentStatus(), err
	}
	aiAgent.mu.Lock()
	a.aiAgentLoad()
	aiAgent.st.Token = tok
	err = a.aiAgentSave()
	aiAgent.mu.Unlock()
	return a.GetAIAgentStatus(), err
}

// DisconnectAIAgent — кнопка «Відключити» на віджеті.
func (a *App) DisconnectAIAgent() AIAgentStatus {
	aiKickedUntil.Store(time.Now().Add(aiDisconnectFor).UnixMilli())
	aiAgent.actMu.Lock()
	aiAgent.current = nil
	aiAgent.lastSeen = time.Time{}
	aiAgent.actMu.Unlock()
	a.aiEditFinishAll()
	a.emit("aiagent:activity", a.aiAgentActivitySnapshot())
	return a.GetAIAgentStatus()
}

// AllowAIAgentAgain знімає відключення агента (кнопка «Дозволити знову»).
func (a *App) AllowAIAgentAgain() AIAgentStatus {
	aiKickedUntil.Store(0)
	return a.GetAIAgentStatus()
}
