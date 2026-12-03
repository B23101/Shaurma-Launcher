// recover.go — відновлення керування сервером після краша лаунчера.
package servers

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
)

// runtimeRecord — те, що лаунчер лишає на диску про живий сервер.
type runtimeRecord struct {
	PID       int    `json:"pid"`
	CreatedNs int64  `json:"createdNs"`
	StartedAt int64  `json:"startedAt"`
	Core      string `json:"core"`
	Port      int    `json:"port"`
	Java      string `json:"java,omitempty"`
}

// runtimeRecordPath — <тека сервера>/.shaurma/server_runtime.json.
func runtimeRecordPath(dir string) string {
	return filepath.Join(dir, ".shaurma", "server_runtime.json")
}

func writeRuntimeRecord(dir string, rec runtimeRecord) {
	path := runtimeRecordPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0644)
}

func readRuntimeRecord(dir string) (runtimeRecord, bool) {
	b, err := os.ReadFile(runtimeRecordPath(dir))
	if err != nil {
		return runtimeRecord{}, false
	}
	var rec runtimeRecord
	if err := json.Unmarshal(b, &rec); err != nil || rec.PID <= 0 {
		return runtimeRecord{}, false
	}
	return rec, true
}

func removeRuntimeRecord(dir string) {
	_ = os.Remove(runtimeRecordPath(dir))
}

// recoveredStdin — заглушка stdin для «усиновленого» процесу.
type recoveredStdin struct{}

var errConsoleLost = errRecoveredConsole{}

type errRecoveredConsole struct{}

func (errRecoveredConsole) Error() string {
	return "консоль сервера недоступна: процес лишився від попереднього запуску лаунчера — команди передати неможливо (зупиніть сервер кнопкою «Стоп»)"
}

func (recoveredStdin) Write([]byte) (int, error) { return 0, errConsoleLost }
func (recoveredStdin) Close() error              { return nil }

// RecoverOrphanedServers — «усиновлення» живих java-процесів після перезапуску лаунчера.
func (a *API) RecoverOrphanedServers() []string {
	return a.manager.AdoptOrphanedServers(a.store.LoadAll(), func(s *Server) int {
		return a.effectiveServerPort(s)
	})
}

// AdoptOrphanedServers перевіряє runtime-записи всіх серверів і бере під контроль ті java-процеси.
func (m *Manager) AdoptOrphanedServers(servers map[string]*Server, portOf func(*Server) int) []string {
	var adopted []string
	for id, srv := range servers {
		rec, ok := readRuntimeRecord(srv.Dir)
		if !ok {
			continue
		}
		if m.adoptRecord(id, srv, rec, portOf, isJavaImage) {
			adopted = append(adopted, id)
		}
	}
	return adopted
}

// adoptRecord усиновлює один сервер.
func (m *Manager) adoptRecord(id string, srv *Server, rec runtimeRecord, portOf func(*Server) int, imageOK func(string) bool) bool {
	snap := snapshotProcess(rec.PID)
	if !snap.Alive || !snap.matches(rec) || !imageOK(snap.Image) {
		removeRuntimeRecord(srv.Dir)
		return false
	}

	m.mu.Lock()
	if _, exists := m.running[id]; exists {
		m.mu.Unlock()
		return false
	}
	port := rec.Port
	if portOf != nil {
		if p := portOf(srv); p > 0 {
			port = p
		}
	}
	proc, err := os.FindProcess(rec.PID)
	if err != nil {
		m.mu.Unlock()
		removeRuntimeRecord(srv.Dir)
		return false
	}
	started := time.UnixMilli(rec.StartedAt)
	pi := &processInfo{
		cmd:       &exec.Cmd{Process: proc},
		stdin:     recoveredStdin{},
		startTime: started,
		status:    ServerStatus{Status: "running", PID: rec.PID, Recovered: true},
		core:      rec.Core,
		dir:       srv.Dir,
		exited:    make(chan struct{}),
		recovered: true,
	}
	m.running[id] = pi
	m.mu.Unlock()

	StartStatsCollection(id, pi, port, srv.Dir, srv.RAMMB)

	buf := m.EnsureBuffer(id)
	logOffset := m.loadRecoveredHistory(id, srv.Dir, buf)
	m.NotifyInstallLine(id, "[SYSTEM] Керування відновлено після перезапуску лаунчера (PID "+strconv.Itoa(rec.PID)+"). Сервер працює далі; вивід консолі повністю відновлено з logs/"+ServerConsoleLogName+", а команди недоступні — зупиніть сервер кнопкою «Стоп».")
	m.notifyStatus(id, pi.status)

	go func() {
		defer crashguard.Recover("m.followLogFile")
		m.followLogFile(id, pi, buf, consoleSourcePath(srv.Dir), logOffset)
	}()

	{
		_f, _a0, _a1, _a2 := m.watchAdopted, id, rec.PID, rec.CreatedNs
		go func() {
			defer crashguard.Recover("m.watchAdopted")
			_f(_a0, _a1, _a2)
		}()
	}
	return true
}

// matches — чи знімок процесу відповідає запису.
func (s processSnapshot) matches(rec runtimeRecord) bool {
	if rec.CreatedNs == 0 || s.CreateNs == 0 {
		return true
	}
	return s.CreateNs == rec.CreatedNs
}

// watchAdopted стежить за «усиновленим» процесом опитуванням.
func (m *Manager) watchAdopted(serverID string, pid int, createdNs int64) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		m.mu.RLock()
		pi, ok := m.running[serverID]
		m.mu.RUnlock()
		if !ok {
			return
		}
		snap := snapshotProcess(pid)
		if snap.Alive && (createdNs == 0 || snap.CreateNs == 0 || snap.CreateNs == createdNs) {
			continue
		}
		m.finalizeAdopted(serverID, pi)
		return
	}
}

// finalizeAdopted — завершення відновленого сервера (аналог хвоста watchProcess, але без Wait.
func (m *Manager) finalizeAdopted(serverID string, pi *processInfo) {
	m.mu.Lock()
	cur, ok := m.running[serverID]
	if !ok || cur != pi {
		m.mu.Unlock()
		return
	}
	pi.mu.Lock()
	pi.status.Status = "stopped"
	pi.status.Recovered = false
	s := pi.status
	pi.mu.Unlock()
	delete(m.running, serverID)
	m.mu.Unlock()

	StopStatsCollection(serverID)
	ClearOnlinePlayers(serverID)
	m.notifyPlayer(serverID, PlayerEvent{Action: "reset", At: time.Now().UnixMilli(), Count: 0, List: []string{}})
	m.notifyStatus(serverID, s)
	removeRuntimeRecord(pi.dir)
	select {
	case <-pi.exited:
	default:
		close(pi.exited)
	}
}
