package main

import (
	"encoding/json"
	"sync"
)

// Bridge — Wails-сервіс, прив'язаний до generic backend_invoke.
type Bridge struct {
	mu  sync.RWMutex
	mod *dllModule
}

// bridgeSvc — глобальний екземпляр сервісу (для колбеків window/tray).
var bridgeSvc *Bridge

func newBridgeService() *Bridge {
	return &Bridge{}
}

// Invoke — єдиний метод, який бачить Wails.
func (b *Bridge) Invoke(method string, argsJSON string) (string, error) {
	b.mu.RLock()
	mod := b.mod
	if mod == nil {
		b.mu.RUnlock()
		return `{"ok":false,"error":"модуль не завантажено"}`, nil
	}
	res := mod.invokeModule(method, argsJSON)
	b.mu.RUnlock()
	return res, nil
}

// swap підміняє активний модуль.
func (b *Bridge) swap(mod *dllModule) {
	b.mu.Lock()
	b.mod = mod
	b.mu.Unlock()
}

// backendDispatch — синхронний виклик внутрішнього методу "__dispatch".
func backendDispatch(event, dataJSON string) string {
	b := bridgeSvc
	if b == nil {
		return ""
	}
	b.mu.RLock()
	mod := b.mod
	b.mu.RUnlock()
	if mod == nil {
		return ""
	}
	args, _ := json.Marshal([]string{event, dataJSON})
	res := mod.invokeModule("__dispatch", string(args))
	var r struct {
		OK     bool   `json:"ok"`
		Result string `json:"result"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal([]byte(res), &r); err != nil || !r.OK {
		return ""
	}
	return r.Result
}
