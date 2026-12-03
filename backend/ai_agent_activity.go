package main

import (
	"time"
)

// AIAgentAction — один виклик інструмента агентом.
type AIAgentAction struct {
	Tool    string `json:"tool"`
	Label   string `json:"label"`
	Target  string `json:"target"`
	Icon    string `json:"icon"`
	Write   bool   `json:"write"`
	Started int64  `json:"started"`
	Millis  int64  `json:"millis"`
	Done    bool   `json:"done"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

// AIAgentActivity — знімок для UI: хто підключений і що робить зараз.
type AIAgentActivity struct {
	Running   bool            `json:"running"`
	Connected bool            `json:"connected"`
	Client    string          `json:"client"`
	LastSeen  int64           `json:"lastSeen"`
	Current   *AIAgentAction  `json:"current,omitempty"`
	Recent    []AIAgentAction `json:"recent"`
	Show      bool            `json:"show"`
}

const aiAgentRecentMax = 40

// aiActionLabel — короткий опис дії для людини.
func aiActionLabel(tool string, args map[string]any) string {
	target := ""
	for _, k := range []string{"pack_id", "build_id", "server_id", "source_id", "key", "query", "project_id", "file"} {
		if v, ok := args[k].(string); ok && v != "" {
			target = v
			break
		}
	}
	if len(target) > 60 {
		target = target[:60] + "…"
	}
	if target == "" {
		return tool
	}
	return tool + " · " + target
}

func (a *App) aiAgentActivitySnapshot() AIAgentActivity {
	rt := &aiAgent
	rt.mu.Lock()
	running := rt.srv != nil
	rt.mu.Unlock()
	rt.actMu.Lock()
	defer rt.actMu.Unlock()
	rt.mu.Lock()
	show := !rt.st.HideIndicator
	rt.mu.Unlock()
	out := AIAgentActivity{Running: running, Client: rt.client, Recent: append([]AIAgentAction{}, rt.recent...), Show: show}
	if !rt.lastSeen.IsZero() {
		out.LastSeen = rt.lastSeen.UnixMilli()
		out.Connected = running && time.Since(rt.lastSeen) < 2*time.Minute
	}
	if rt.current != nil {
		c := *rt.current
		out.Current = &c
	}
	return out
}

// GetAIAgentActivity — для індикатора й журналу в UI.
func (a *App) GetAIAgentActivity() AIAgentActivity { return a.aiAgentActivitySnapshot() }

func (a *App) aiAgentTouch(client string) {
	rt := &aiAgent
	rt.actMu.Lock()
	rt.lastSeen = time.Now()
	if client != "" {
		if len(client) > 60 {
			client = client[:60]
		}
		rt.client = client
	}
	rt.actMu.Unlock()
	a.emit("aiagent:activity", a.aiAgentActivitySnapshot())
}

func (a *App) aiAgentBegin(act AIAgentAction) {
	rt := &aiAgent
	rt.actMu.Lock()
	rt.lastSeen = time.Now()
	rt.current = &act
	rt.actMu.Unlock()
	a.emit("aiagent:activity", a.aiAgentActivitySnapshot())
}

func (a *App) aiAgentEnd(act AIAgentAction, err string) {
	rt := &aiAgent
	act.Done, act.OK, act.Error = true, err == "", err
	act.Millis = time.Now().UnixMilli() - act.Started
	rt.actMu.Lock()
	rt.lastSeen = time.Now()
	rt.current = nil
	rt.recent = append([]AIAgentAction{act}, rt.recent...)
	if len(rt.recent) > aiAgentRecentMax {
		rt.recent = rt.recent[:aiAgentRecentMax]
	}
	rt.actMu.Unlock()
	a.emit("aiagent:activity", a.aiAgentActivitySnapshot())
}
