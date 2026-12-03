package main

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"
)

// aiAgentStart піднімає HTTP-сервер (мʼютекс НЕ тримати).
func (a *App) aiAgentStart() error {
	rt := &aiAgent
	rt.mu.Lock()
	defer rt.mu.Unlock()
	a.aiAgentLoad()
	if rt.srv != nil {
		return nil
	}
	if rt.st.Token == "" {
		tok, err := newAIAgentToken()
		if err != nil {
			rt.lastErr = err.Error()
			return err
		}
		rt.st.Token = tok
		_ = a.aiAgentSave()
	}
	var ln net.Listener
	var err error
	first, span := aiAgentDefaultPort, aiAgentPortSpan
	if rt.st.Port >= 1024 && rt.st.Port <= 65535 {
		first, span = rt.st.Port, 1
	}
	for p := first; p < first+span; p++ {
		ln, err = net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(p))
		if err == nil {
			rt.port = p
			break
		}
	}
	if ln == nil {
		rt.lastErr = "немає вільного порту"
		return fmt.Errorf("ai agent: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", a.aiAgentHandler)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
	}
	rt.srv, rt.ln, rt.lastErr = srv, ln, ""
	a.aiAgentWriteRuntime(rt.port)
	go func() {
		defer crashguard.Recover("serve")
		_ = srv.Serve(ln)
	}()
	return nil
}

func (a *App) aiAgentStop() {
	a.aiEditFinishAll()
	a.aiAgentRemoveRuntime()
	rt := &aiAgent
	rt.mu.Lock()
	srv := rt.srv
	rt.srv, rt.ln = nil, nil
	rt.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func aiAgentHostOK(host string) bool {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	return h == "127.0.0.1" || h == "localhost" || h == "[::1]" || h == "::1"
}

func (a *App) aiAgentHandler(w http.ResponseWriter, r *http.Request) {
	defer crashguard.Recover("handler")
	if !aiAgentHostOK(r.Host) || r.Header.Get("Origin") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	aiAgent.mu.Lock()
	st := aiAgent.st
	aiAgent.mu.Unlock()
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if st.Token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(st.Token)) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if until := aiKickedUntil.Load(); until > time.Now().UnixMilli() {
		var peek rpcRequest
		raw, _ := io.ReadAll(io.LimitReader(r.Body, aiAgentMaxBody))
		_ = json.Unmarshal(raw, &peek)
		if len(peek.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if peek.Method == "ping" {
			writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: peek.ID, Result: map[string]any{}})
			return
		}
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: peek.ID, Error: &rpcError{-32001, "Користувач відключив вас від лаунчера. Припиніть роботу, нових викликів не робіть і повідомте користувача, що вас відключено."}})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, aiAgentMaxBody))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var ip struct {
			ClientInfo struct {
				Name string `json:"name"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &ip)
		a.aiAgentTouch(ip.ClientInfo.Name)
		a.aiAgentApplyClientIdentity(ip.ClientInfo.Name)
		resp.Result = map[string]any{
			"protocolVersion": aiAgentProtocol,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "shaurma-launcher", "version": a.GetVersion()},
			"instructions": "Ви керуєте лаунчером Minecraft. СПЕРШУ викличте get_instructions (правильні кроки й уроки попередніх сесій), потім get_overview. Дізнались щось важливе — add_lesson. Перед ризикованими змінами модів: " +
				"create_world_snapshot і/або duplicate_build (експерименти на копії). Після змін — launch_build, wait_for_console " +
				"(«Done»/«Sound engine started»), потім get_console / read_log_file / diagnose_pack. При краші: read_log_file " +
				"(crash-reports), diagnose_pack → apply_repair, toggle_mod підозрілих модів, restore_mod_backup після невдалого оновлення. " +
				"Серверами керуйте через list_servers / start_server / get_server_console. Якщо користувач просить сервер для збірки або «збірку й сервер» на тему: створи збірку, потім create_server_for_build (клієнтські моди відсікаються автоматично), start_server, wait_for_server_console(«Done»), а далі start_world_test зі server=127.0.0.1:порт; упав сервер — read_server_crash і toggle_server_content винуватця. Плагіни серверів: install_server_content kind=plugins, list_server_mods_or_plugins, update_server_content. Змінні інструменти доступні лише якщо " +
				"користувач дозволив зміни. Непотрібний контент видаляйте через delete_mod/delete_content; toggle_mod/toggle_content залишайте для тимчасових тестів. Про великі зміни коротко повідомляйте користувача. ЗАХИСТ ДАНИХ: якщо інструмент відповів, що збірка чи сервер належать користувачу, спитайте його «редагуємо поточну чи робимо копію?» (duplicate_build / duplicate_server), а confirm_edit_original=true передавайте лише після прямої відповіді. Інші дії, перед якими користувач налаштував «питати», відхиляються з проханням спитати: тоді опишіть дію, дочекайтесь згоди й повторіть із user_confirmed=true. Політики користувача (завжди копія тощо) виконуйте без запитань. Керування грою (потрібне право «Керування грою» і встановлений агент): запускайте гру через launch_build (вона йде під окремим акаунтом ШІ, не гравця), дивіться game_screenshot, керуйте game_key / game_mouse_move / game_mouse_click / game_chat. Другий гравець для тестів мультиплеєра: launch_build з client=2 і вхід обох клієнтів на локальний сервер. ШІ заходить лише на локальні адреси. Мод, зібраний в IDE: add_mod_source (шлях до jar), далі launch_build: лаунчер сам оновить мод перед запуском.",
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": aiAgentToolList(st)}
	case "tools/call":
		resp.Result = a.aiAgentCall(req.Params, st)
	default:
		resp.Error = &rpcError{-32601, "method not found"}
	}
	writeRPC(w, resp)
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func toolText(text string, isErr bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
}

func (a *App) aiAgentCall(params json.RawMessage, st aiAgentState) (out map[string]any) {
	var p struct {
		Name string         `json:"name"`
		Args map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return toolText("invalid params", true)
	}
	t, ok := aiAgentTools[p.Name]
	if !ok {
		return toolText("unknown tool: "+p.Name, true)
	}
	if t.write && !st.allows(aiToolCat[p.Name]) {
		return toolText("Цей інструмент змінює дані, а користувач не дозволив агенту категорію «"+aiPermLabel(aiToolCat[p.Name])+
			"» (Налаштування → ШІ-агент → Права).", true)
	}
	if t.write {
		if msg := a.aiProtectCheck(p.Name, p.Args, st); msg != "" {
			return toolText(msg, true)
		}
		if msg := a.aiAskCheck(p.Name, p.Args, st); msg != "" {
			return toolText(msg, true)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			crashguard.Report("ai_agent_api.go:tool:"+p.Name, r, nil)
			out = toolText(fmt.Sprintf("internal error: %v", r), true)
		}
	}()
	if p.Args == nil {
		p.Args = map[string]any{}
	}
	for _, k := range []string{"name", "description", "new_name", "alias", "motd", "content", "command", "query"} {
		if v, ok := p.Args[k].(string); ok && (!utf8.ValidString(v) || strings.ContainsRune(v, '�')) {
			return toolText("Параметр "+k+" містить некоректні символи (схоже на збите кодування). Надішліть текст у UTF-8.", true)
		}
	}
	if t.write {
		launchlog.Component("AIAgent").Info("tool %s", p.Name)
	}
	act := AIAgentAction{Tool: p.Name, Label: aiToolTitle(p.Name), Target: a.aiTargetName(p.Args), Icon: aiToolIcon(p.Name, t.write), Write: t.write, Started: time.Now().UnixMilli()}
	a.aiAgentBegin(act)
	runErr := ""
	defer func() {
		if r := recover(); r != nil {
			a.aiAgentEnd(act, "internal error")
			panic(r)
		}
		a.aiAgentEnd(act, runErr)
	}()
	editPack := ""
	if t.write {
		editPack = aiEditPackFor(p.Args)
		a.aiEditBegin(editPack, aiHumanLabel(p.Name, p.Args))
	}
	res, err := t.run(a, argMap(p.Args))
	if err == nil {
		if tg := aiResultTarget(p.Name, res); tg != "" {
			act.Target = tg
		}
	}
	if t.write {
		if editPack == "" && err == nil {
			if id := aiEditCreatedID(res); id != "" && (p.Name == "create_build" || p.Name == "duplicate_build" || p.Name == "create_modpack_from_project") {
				editPack = id
				a.aiProvenanceMark("build", id)
				a.aiEditBegin(editPack, aiHumanLabel(p.Name, p.Args))
			}
		}
		if editPack != "" {
			a.aiEditRecord(editPack, aiEditChangeFor(p.Name, p.Args, res, err))
		}
	}
	if err != nil {
		runErr = err.Error()
		if len(runErr) > 200 {
			runErr = runErr[:200] + "…"
		}
		return toolText(err.Error(), true)
	}
	if img, ok := res.(aiImage); ok {
		return map[string]any{"content": []map[string]any{
			{"type": "image", "data": base64.StdEncoding.EncodeToString(img.Data), "mimeType": img.Mime},
			{"type": "text", "text": img.Text},
		}, "isError": false}
	}
	var text string
	if s, ok := res.(string); ok {
		text = s
	} else {
		b, merr := json.Marshal(res)
		if merr != nil {
			return toolText(merr.Error(), true)
		}
		text = string(b)
	}
	if len(text) > aiAgentMaxReply {
		text = text[:aiAgentMaxReply] + "\n…[обрізано; уточніть запит: limit/offset/query]"
	}
	return toolText(text, false)
}

// ai-agent-runtime.json у теці конфігурації.
func (a *App) aiAgentRuntimePath() string {
	return filepath.Join(a.cfg.ConfigDir(), "ai-agent-runtime.json")
}

func (a *App) aiAgentWriteRuntime(port int) {
	_ = atomicfile.WriteJSONAtomic(a.aiAgentRuntimePath(), map[string]any{
		"pid": os.Getpid(), "port": port, "url": "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp", "started": time.Now().Unix(),
	})
}

func (a *App) aiAgentRemoveRuntime() { _ = os.Remove(a.aiAgentRuntimePath()) }
