// api.go — Wails API-методи для серверного менеджера.
package servers

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strconv"
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modsource"
	"shaurma-launcher-backend/internal/safedel"
)

// API — загальний контекст для серверних API-викликів.
type API struct {
	// preStart — викликається на початку кожного запуску (кнопка, мережа, віддалений запуск): звільнити порт від
	// «сторожа» вимкненого сервера (wakeproxy), інакше перевірка порту побачить його зайнятим.
	preStart       func(serverID string)
	store          *Store
	manager        *Manager
	dataDir        string
	javaInst       *java.Installer
	createMu       sync.Mutex
	backupMu       sync.RWMutex
	backupProgress func(serverID string, p BackupProgress)
	importProgress func(serverID string, p WorldImportProgress)
	backupLocksMu  sync.Mutex
	backupLocks    map[string]*sync.Mutex
	netNotifyMu    sync.RWMutex
	netNotify      func(proxyID, serverID, message string)
	versions       *custompack.VersionsProvider
}

// NewAPI створює серверний API з поточним dataDir та java-інсталером.
func NewAPI(dataDir string, javaInst *java.Installer, versions *custompack.VersionsProvider) *API {
	return &API{
		store:    NewStore(dataDir),
		manager:  NewManager(),
		dataDir:  dataDir,
		javaInst: javaInst,
		versions: versions,
	}
}

// Store повертає store для зовнішнього використання (App).
func (a *API) Store() *Store { return a.store }

// Manager повертає менеджер процесів.
func (a *API) Manager() *Manager { return a.manager }

// ListServers повертає список всіх серверів зі статусами.
func (a *API) ListServers() ([]ServerView, error) {
	servers := a.store.LoadAll()
	out := make([]ServerView, 0, len(servers))
	for _, srv := range servers {
		view := a.toView(srv)
		out = append(out, view)
	}
	return out, nil
}

// GetServer повертає сервер за ID.
func (a *API) GetServer(id string) (ServerView, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return ServerView{}, err
	}
	return a.toView(srv), nil
}

// DetectCore аналізує папку за маркерами ядра.
func (a *API) DetectCore(dir string) (CoreDetectResult, error) {
	return DetectCore(dir)
}

// AddServerFromFolder імпортує існуючий сервер з папки.
func (a *API) AddServerFromFolder(dir string, name string, ramMB int, acceptEULA bool) (ServerView, error) {
	det, err := DetectCore(dir)
	if err != nil {
		return ServerView{}, err
	}
	if det.Confidence == "low" {
		return ServerView{}, fmt.Errorf("низька впевненість у визначенні ядра: %s", strings.Join(det.Messages, "; "))
	}

	if !acceptEULA && det.Core != CoreVelocity {
		eulaPath := filepath.Join(dir, "eula.txt")
		if _, err := os.Stat(eulaPath); os.IsNotExist(err) {
			return ServerView{}, fmt.Errorf("прийміть EULA Minecraft (створіть eula.txt з eula=true)")
		}
		data, _ := os.ReadFile(eulaPath)
		if !strings.Contains(string(data), "eula=true") {
			return ServerView{}, fmt.Errorf("прийміть EULA Minecraft (eula.txt має містити eula=true)")
		}
	}

	if name == "" {
		name = filepath.Base(dir)
	}
	if ramMB == 0 {
		ramMB = RecommendRAMMB(8192, det.Core)
	}

	srv := &Server{
		ID:        generateID(),
		Name:      name,
		Dir:       dir,
		Core:      det.Core,
		MCVersion: det.MCVersion,
		LoaderVer: det.LoaderVer,
		JavaMajor: det.JavaMajor,
		RAMMB:     ramMB,
		Port:      det.Port,
		CreatedAt: NowMs(),
	}

	if err := a.store.Save(srv); err != nil {
		return ServerView{}, fmt.Errorf("збереження сервера: %w", err)
	}

	return a.toView(srv), nil
}

// validateCoreCompatible перевіряє.
func (a *API) validateCoreCompatible(core, mcVersion, loaderVer string) error {
	if !minCoreMCVersionOK(core, mcVersion) {
		return fmt.Errorf("%s не підтримує Minecraft %s — оберіть іншу версію гри або інше ядро", CoreLabel(core), mcVersion)
	}
	switch core {
	case CoreFabric, CoreForge, CoreNeoForge, CoreQuilt:
		if a.versions == nil {
			return nil
		}
		list, err := a.versions.GetLoaderVersions(custompack.Loader(core), mcVersion)
		if err != nil {
			return nil
		}
		if len(list) == 0 {
			return fmt.Errorf("%s не підтримує Minecraft %s — оберіть іншу версію гри або інше ядро", CoreLabel(core), mcVersion)
		}
		if loaderVer != "" {
			found := false
			for _, v := range list {
				if v.Version == loaderVer {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("версія %s ядра %s не існує для Minecraft %s", loaderVer, CoreLabel(core), mcVersion)
			}
		}
		return nil
	case CorePaper:
		list, err := getPaperBuilds(mcVersion)
		if err != nil {
			return nil
		}
		if len(list) == 0 {
			return fmt.Errorf("Paper не має білдів для Minecraft %s — оберіть іншу версію гри", mcVersion)
		}
		return nil
	case CorePurpur:
		list, err := getPurpurVersions(mcVersion)
		if err != nil {
			return nil
		}
		if len(list) == 0 {
			return fmt.Errorf("Purpur не має білдів для Minecraft %s — оберіть іншу версію гри", mcVersion)
		}
		return nil
	default:
		return nil
	}
}

// CreateServer створює новий сервер (встановлює ядро).
func (a *API) CreateServer(req NewServerRequest) (ServerView, error) {
	if req.Name == "" {
		return ServerView{}, fmt.Errorf("назва сервера обов'язкова")
	}
	if req.Core == "" {
		return ServerView{}, fmt.Errorf("ядро сервера обов'язкове")
	}
	if req.MCVersion == "" && req.Core != CoreVelocity {
		return ServerView{}, fmt.Errorf("версія Minecraft обов'язкова")
	}
	if !req.AcceptEULA {
		return ServerView{}, fmt.Errorf("прийміть EULA Minecraft")
	}

	if req.Core != CoreVanilla && req.Core != CoreVelocity {
		if err := a.validateCoreCompatible(req.Core, req.MCVersion, req.LoaderVer); err != nil {
			return ServerView{}, err
		}
	}

	javaMajor := req.JavaMajor
	if javaMajor == 0 {
		if req.Core == CoreVelocity {
			javaMajor = velocityJavaForVersion(req.LoaderVer)
		} else {
			javaMajor = JavaMajorForVersion(req.MCVersion)
		}
	}

	ramMB := req.RAMMB
	if ramMB == 0 {
		ramMB = RecommendRAMMB(8192, req.Core)
	}

	a.createMu.Lock()
	defer a.createMu.Unlock()

	configuredServers := a.store.LoadAll()
	port := req.Port
	if req.RequirePort {
		if port < 1 || port > 65534 {
			return ServerView{}, fmt.Errorf("port must be between 1 and 65534")
		}
		if reservedServerPorts(configuredServers, "")[port] || !canBindServerPort(port) {
			return ServerView{}, fmt.Errorf("порт %d зайнятий або недоступний", port)
		}
	} else {
		port = ScanFreePort(req.Port, configuredServers, "", a.manager.IsRunning)
	}
	if port == 0 {
		return ServerView{}, fmt.Errorf("не знайдено вільного порту для сервера")
	}

	var updates []PropUpdate
	if req.Core != CoreVelocity {
		if req.OnlineMode != nil {
			updates = append(updates, PropUpdate{Key: "online-mode", Value: strconv.FormatBool(*req.OnlineMode)})
		}
		if req.CommandBlocks != nil && PropStatus(PropertiesSchema["enable-command-block"], req.MCVersion) == "" {
			updates = append(updates, PropUpdate{Key: "enable-command-block", Value: strconv.FormatBool(*req.CommandBlocks)})
		}
		if req.MaxPlayers != nil {
			value := strconv.Itoa(*req.MaxPlayers)
			if err := ValidateProperty("max-players", value); err != nil {
				return ServerView{}, err
			}
			updates = append(updates, PropUpdate{Key: "max-players", Value: value})
		}
		if req.MOTD != nil {
			if hasControlChars(*req.MOTD) {
				return ServerView{}, fmt.Errorf("опис сервера має бути в одному рядку")
			}
			updates = append(updates, PropUpdate{Key: "motd", Value: *req.MOTD})
		}
	}

	dir := req.Dir
	if dir == "" {
		folder := strings.TrimSpace(req.ID)
		if folder == "" {
			folder = SanitizeServerFolder(req.Name)
		} else {
			folder = SanitizeServerFolder(folder)
		}
		dir = filepath.Join(a.dataDir, "servers", folder)
		if _, err := os.Stat(filepath.Join(dir, ".shaurma", "server.json")); err == nil {
			return ServerView{}, fmt.Errorf("ID «%s» уже зайнятий — оберіть інший", folder)
		}
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return ServerView{}, fmt.Errorf("створення папки: %w", err)
	}

	eulaPath := filepath.Join(dir, "eula.txt")
	if err := os.WriteFile(eulaPath, []byte("eula=true\n"), 0644); err != nil {
		return ServerView{}, fmt.Errorf("запис eula.txt: %w", err)
	}

	srv := &Server{
		ID:          generateID(),
		Name:        req.Name,
		Dir:         dir,
		Core:        req.Core,
		MCVersion:   req.MCVersion,
		LoaderVer:   req.LoaderVer,
		JavaMajor:   javaMajor,
		RAMMB:       ramMB,
		JvmArgs:     req.JvmArgs,
		ProgramArgs: req.ProgramArgs,
		Port:        port,
		CreatedAt:   NowMs(),
	}

	if srv.Core == CoreVelocity {
		if !fileExists(filepath.Join(dir, "velocity.toml")) {
			if err := a.applyNetwork(srv, NewNetwork(srv)); err != nil {
				return ServerView{}, err
			}
		}
	} else if !fileExists(filepath.Join(dir, "server.properties")) || len(updates) > 0 || req.RequirePort {
		updates = append(updates,
			PropUpdate{Key: "server-port", Value: strconv.Itoa(port)},
			PropUpdate{Key: "allow-flight", Value: "true"},
		)
		if err := WriteServerPropertiesForVersion(dir, srv.MCVersion, updates); err != nil {
			return ServerView{}, err
		}
	}

	if err := a.store.Save(srv); err != nil {
		return ServerView{}, fmt.Errorf("збереження: %w", err)
	}

	return a.toView(srv), nil
}

// CheckServerFolder перевіряє ID сервера (ім'я теки) до створення.
func (a *API) CheckServerFolder(name string) ServerFolderCheck {
	raw := strings.TrimSpace(name)
	res := ServerFolderCheck{Folder: SanitizeServerFolder(raw)}
	if raw == "" {
		return res
	}
	if res.Folder != raw {
		res.Reason = "ID не можна використати як є — заборонені символи прибрано"
	}
	dir := filepath.Join(a.dataDir, "servers", res.Folder)
	if _, err := os.Stat(filepath.Join(dir, ".shaurma", "server.json")); err == nil {
		res.Free = false
		res.Reason = "ID уже зайнятий іншим сервером"
		return res
	}
	res.Free = true
	return res
}

// RenameServerFolder змінює ID сервера = ім'я його теки на диску (як зміна ID збірки).
func (a *API) RenameServerFolder(id, newFolder string) (ServerView, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return ServerView{}, err
	}
	if a.manager.IsRunning(id) {
		return ServerView{}, fmt.Errorf("зупиніть сервер перед зміною ID")
	}
	if strings.TrimSpace(newFolder) == "" {
		return ServerView{}, fmt.Errorf("вкажіть ID сервера")
	}
	folder := SanitizeServerFolder(newFolder)
	if filepath.Base(srv.Dir) == folder {
		return a.toView(srv), nil
	}
	newDir := filepath.Join(filepath.Dir(srv.Dir), folder)
	if _, err := os.Stat(newDir); err == nil {
		return ServerView{}, fmt.Errorf("тека «%s» вже зайнята", folder)
	}
	oldDir := srv.Dir
	if err := os.Rename(oldDir, newDir); err != nil {
		return ServerView{}, fmt.Errorf("перейменування теки: %w", err)
	}
	srv.Dir = newDir
	if err := a.store.Save(srv); err != nil {
		_ = os.Rename(newDir, oldDir)
		srv.Dir = oldDir
		return ServerView{}, fmt.Errorf("збереження: %w", err)
	}
	return a.toView(srv), nil
}

// DeleteServer видаляє сервер з індексу.
func (a *API) DeleteServer(id string) error {
	if a.manager.IsRunning(id) {
		_ = a.manager.Stop(id, false)
	}
	if err := a.store.Delete(id); err != nil {
		return err
	}
	a.SyncNetworksFor(id)
	return nil
}

// DeleteServerWithFiles зупиняє сервер.
func (a *API) DeleteServerWithFiles(id string) error {
	srv, err := a.store.Get(id)
	if err != nil {
		return err
	}
	if a.manager.IsRunning(id) {
		_ = a.manager.Stop(id, false)
	}
	if err := a.store.Delete(id); err != nil {
		return err
	}
	a.SyncNetworksFor(id)
	return safedel.RemoveAll(srv.Dir)
}

// SaveServerConfig оновлює конфігурацію сервера.
func (a *API) SaveServerConfig(id string, patch ServerConfigPatch) (ServerView, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return ServerView{}, err
	}

	if patch.Name != nil {
		srv.Name = *patch.Name
	}
	if patch.RAMMB != nil {
		srv.RAMMB = *patch.RAMMB
	}
	if patch.JvmArgs != nil {
		srv.JvmArgs = *patch.JvmArgs
	}
	if patch.ProgramArgs != nil {
		srv.ProgramArgs = *patch.ProgramArgs
	}
	if patch.Port != nil {
		if a.manager.IsRunning(id) {
			return ServerView{}, fmt.Errorf("неможливо змінити порт поки сервер запущено")
		}
		if *patch.Port != srv.Port {
			check := CheckPortFree(*patch.Port, a.store.LoadAll(), id, a.manager.IsRunning)
			if !check.Free {
				return ServerView{}, fmt.Errorf("порт %d зайнятий: %s", *patch.Port, check.Holder)
			}
		}
		srv.Port = *patch.Port
	}
	if patch.Icon != nil {
		srv.Icon = *patch.Icon
		if *patch.Icon != "" {
			_ = ResetLauncherIcon(srv.Dir)
			srv.LauncherIconPath = ""
		}
	}
	if patch.Color != nil {
		srv.Color = *patch.Color
	}
	if patch.Notes != nil {
		srv.Notes = *patch.Notes
	}
	if patch.JavaMajor != nil {
		srv.JavaMajor = *patch.JavaMajor
	}
	if patch.AutoBackup != nil {
		cfg := *patch.AutoBackup
		if cfg.IntervalMin < 0 {
			cfg.IntervalMin = 0
		}
		if cfg.IntervalMin > 0 && cfg.IntervalMin < 5 {
			cfg.IntervalMin = 5
		}
		if cfg.KeepCount < 0 {
			cfg.KeepCount = 0
		}
		if cfg.KeepDays < 0 {
			cfg.KeepDays = 0
		}
		if cfg.MaxPerDay < 0 {
			cfg.MaxPerDay = 0
		}
		if cfg.MaxPerDay > 96 {
			cfg.MaxPerDay = 96
		}
		srv.AutoBackup = cfg
	}
	if patch.AutoStartP2P != nil {
		srv.AutoStartP2P = *patch.AutoStartP2P
	}
	if patch.IdleStopMin != nil {
		n := *patch.IdleStopMin
		if n < 0 {
			n = 0
		}
		if n > 24*60 {
			n = 24 * 60
		}
		srv.IdleStopMin = n
	}
	if patch.WakeOnJoin != nil {
		srv.WakeOnJoin = *patch.WakeOnJoin
	}

	if err := a.store.Save(srv); err != nil {
		return ServerView{}, err
	}
	if patch.Port != nil || patch.Name != nil {
		a.SyncNetworksFor(id)
	}
	return a.toView(srv), nil
}

// coreArtifactFiles — файли, які створює саме ядро (не гравець).
var coreArtifactFiles = []string{
	"server.jar",
	"fabric-server-launch.jar",
	"fabric-installer.jar",
	"quilt-server-launch.jar",
	"quilt-installer.jar",
	"velocity.jar",
	"launch_config.json",
	"run.bat",
	"run.sh",
	"user_jvm_args.txt",
}

// coreArtifactDirs — теки, які цілком належать ядру (кеш бібліотек і завантаженого серверного jar).
var coreArtifactDirs = []string{
	"libraries",
	"versions",
	"bundler",
	".fabric",
	".quilt",
}

// removeCoreArtifacts прибирає слід старого ядра перед встановленням нового.
func removeCoreArtifacts(dir string) error {
	for _, name := range coreArtifactFiles {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lower := strings.ToLower(e.Name())
		if !strings.HasSuffix(lower, ".jar") {
			continue
		}
		isCoreJar := false
		for _, p := range []string{"forge-", "neoforge-", "fabric-", "quilt-", "paper-", "purpur-"} {
			if strings.HasPrefix(lower, p) {
				isCoreJar = true
				break
			}
		}
		if !isCoreJar {
			continue
		}
		if lower == "fabric-server-launch.jar" || lower == "quilt-server-launch.jar" {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}

	for _, name := range coreArtifactDirs {
		if err := safedel.RemoveAll(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// ChangeServerCore замінює ядро (і/або версію гри/лоадера) вже створеного сервера.
func (a *API) ChangeServerCore(id string, req ChangeCoreRequest) (ServerView, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return ServerView{}, err
	}
	if a.manager.IsRunning(id) {
		return ServerView{}, fmt.Errorf("зупиніть сервер перед зміною ядра")
	}

	core := strings.TrimSpace(req.Core)
	if core == "" {
		core = srv.Core
	}
	if _, ok := coreInstallers[core]; !ok {
		return ServerView{}, fmt.Errorf("невідоме ядро: %s", core)
	}

	mcVersion := strings.TrimSpace(req.MCVersion)
	if mcVersion == "" {
		mcVersion = srv.MCVersion
	}
	if mcVersion == "" && core != CoreVelocity {
		return ServerView{}, fmt.Errorf("вкажіть версію Minecraft")
	}

	loaderVer := strings.TrimSpace(req.LoaderVer)
	if loaderVer == "" && core == srv.Core && mcVersion == srv.MCVersion {
		loaderVer = srv.LoaderVer
	}

	if core == srv.Core && mcVersion == srv.MCVersion && loaderVer == srv.LoaderVer {
		return a.toView(srv), nil
	}

	if core != CoreVanilla && core != CoreVelocity {
		if err := a.validateCoreCompatible(core, mcVersion, loaderVer); err != nil {
			return ServerView{}, err
		}
	}

	javaMajor := req.JavaMajor
	if javaMajor == 0 {
		if core == CoreVelocity {
			javaMajor = velocityJavaForVersion(loaderVer)
		} else {
			javaMajor = JavaMajorForVersion(mcVersion)
		}
	}

	if err := removeCoreArtifacts(srv.Dir); err != nil {
		return ServerView{}, fmt.Errorf("прибирання старого ядра: %w", err)
	}

	srv.Core = core
	srv.MCVersion = mcVersion
	srv.LoaderVer = loaderVer
	srv.JavaMajor = javaMajor
	if err := a.store.Save(srv); err != nil {
		return ServerView{}, fmt.Errorf("збереження: %w", err)
	}

	var javaPath string
	if a.javaInst != nil {
		a.manager.NotifyInstallStatus(id, "installing")
		a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "java", Percent: -1, Message: fmt.Sprintf("Перевірка Java %d...", srv.JavaMajor)})
		path, javaErr := a.javaInst.EnsureShared(java.ProviderMojang, srv.JavaMajor, "", func(p java.Progress) {
			a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "java", Percent: p.Percent, Message: p.Message})
		}, nil)
		InvalidateJavaPathCache()
		if javaErr != nil {
			a.manager.NotifyInstallStatus(id, "error")
			a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "java", Percent: -1, Message: "Помилка: " + javaErr.Error()})
			return a.toView(srv), fmt.Errorf("Java %d не вдалося встановити: %w", srv.JavaMajor, javaErr)
		}
		javaPath = path
	} else {
		javaPath, _ = FindJavaPath(srv.JavaMajor)
	}

	a.manager.NotifyInstallStatus(id, "installing")
	if err := InstallCore(srv, javaPath, func(p ServerInstallProgress) {
		a.manager.NotifyInstallProgress(id, p)
	}); err != nil {
		a.manager.NotifyInstallStatus(id, "error")
		a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "core", Percent: -1, Message: "Помилка: " + err.Error()})
		return a.toView(srv), fmt.Errorf("встановлення ядра: %w", err)
	}

	if err := a.store.Save(srv); err != nil {
		return ServerView{}, fmt.Errorf("збереження: %w", err)
	}
	a.manager.NotifyInstallStatus(id, "stopped")
	return a.toView(srv), nil
}

// StartServer запускає сервер.
// SetPreStartHook — див. API.preStart.
func (a *API) SetPreStartHook(fn func(serverID string)) { a.preStart = fn }

func (a *API) StartServer(id string) error {
	if a.preStart != nil {
		a.preStart(id)
	}
	srv, err := a.store.Get(id)
	if err != nil {
		return err
	}

	if a.manager.IsRunning(id) {
		return fmt.Errorf("сервер вже запущено")
	}

	port := a.effectiveServerPort(srv)
	portCheck := CheckPortFree(port, a.store.LoadAll(), srv.ID, a.manager.IsRunning)
	if !portCheck.Free {
		return fmt.Errorf(
			"порт %d зайнятий: %s. Змініть server-port у server.properties (вкладка «Властивості») або зупиніть «%s»",
			port, portCheck.Holder, portCheck.Holder)
	}

	if srv.Core == CoreVelocity {
		if net, err := LoadNetwork(srv.Dir); err == nil {
			if err := a.applyNetwork(srv, net); err != nil {
				log.Printf("[network] %s: %v", srv.Name, err)
			}
		}
	}
	if err := a.prepareAndStart(srv); err != nil {
		return err
	}
	a.afterUserStart(srv)
	return nil
}

// effectiveServerPort повертає актуальний порт сервера.
func (a *API) effectiveServerPort(srv *Server) int {
	path := filepath.Join(srv.Dir, "server.properties")
	if _, err := os.Stat(path); err != nil {
		return srv.Port
	}
	props := parsePropertiesFile(path)
	raw, ok := props["server-port"]
	if !ok {
		return srv.Port
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return srv.Port
	}
	if port != srv.Port {
		srv.Port = port
		_ = a.store.Save(srv)
	}
	return port
}

// prepareAndStart готує і запускає один сервер.
func (a *API) prepareAndStart(srv *Server) error {
	id := srv.ID
	if len(a.SyncServerSources(srv)) > 0 {
		log.Printf("[servers] %s: синхронізація джерел модів завершилась із попередженнями", srv.Name)
	}
	var javaPath string
	if a.javaInst != nil {
		a.manager.NotifyInstallStatus(id, "installing")
		a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "java", Percent: -1, Message: fmt.Sprintf("Перевірка Java %d...", srv.JavaMajor)})
		path, javaErr := a.javaInst.EnsureShared(java.ProviderMojang, srv.JavaMajor, "", func(p java.Progress) {
			a.manager.NotifyInstallProgress(id, ServerInstallProgress{
				Stage:   "java",
				Percent: p.Percent,
				Message: p.Message,
			})
		}, nil)
		InvalidateJavaPathCache()
		if javaErr != nil {
			a.manager.NotifyInstallStatus(id, "error")
			a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "java", Percent: -1, Message: "Помилка: " + javaErr.Error()})
			return fmt.Errorf("Java %d не вдалося встановити: %w", srv.JavaMajor, javaErr)
		}
		javaPath = path
	} else {
		javaPath, _ = FindJavaPath(srv.JavaMajor)
		if javaPath == "" {
			return fmt.Errorf("Java %d не знайдена", srv.JavaMajor)
		}
	}

	if !CoreInstalled(srv) {
		a.manager.NotifyInstallStatus(id, "installing")
		if err := InstallCore(srv, javaPath, func(p ServerInstallProgress) {
			a.manager.NotifyInstallProgress(id, p)
		}); err != nil {
			a.manager.NotifyInstallStatus(id, "error")
			a.manager.NotifyInstallProgress(id, ServerInstallProgress{Stage: "core", Percent: -1, Message: "Помилка: " + err.Error()})
			return fmt.Errorf("встановлення ядра: %w", err)
		}
		if err := a.store.Save(srv); err != nil {
			log.Printf("[servers] не вдалося зберегти LoaderVer після встановлення: %v", err)
		}
	}

	startErr := a.manager.Start(srv, javaPath)
	if startErr == nil {
		a.scheduleAutoBackup(id)
		if cfg := srv.AutoBackup; cfg.Enabled && cfg.BackupOnStart {
			{
				_f, _a0, _a1 := a.runAutoBackups, srv, cfg
				go func() {
					defer crashguard.Recover("a.runAutoBackups")
					_f(_a0, _a1)
				}()
			}
		}
	}
	return startErr
}

// StopServer зупиняє сервер.
func (a *API) StopServer(id string, graceful bool) error {
	if graceful {
		if srv, ok := a.store.GetNoErr(id); ok {
			a.beforeUserStop(srv)
		}
	}
	err := a.manager.Stop(id, graceful)
	if err != nil || !graceful {
		return err
	}
	srv, ok := a.store.GetNoErr(id)
	if !ok {
		return nil
	}
	cfg := srv.AutoBackup
	if cfg.Enabled && cfg.BackupOnStop {
		{
			_f, _a0, _a1 := a.runAutoBackups, srv, cfg
			go func() {
				defer crashguard.Recover("a.runAutoBackups")
				_f(_a0, _a1)
			}()
		}
	}
	return nil
}

// SendCommand надсилає команду в консоль сервера.
func (a *API) SendCommand(id string, cmd string) error {
	return a.manager.SendCommand(id, cmd)
}

// ServerStatus повертає статус сервера.
func (a *API) ServerStatus(id string) ServerStatus {
	return a.manager.GetStatus(id)
}

// CheckPortFreeAPI перевіряє порт.
func (a *API) CheckPortFreeAPI(port int) CheckPortResult {
	return CheckPortFree(port, a.store.LoadAll(), "", a.manager.IsRunning)
}

// CheckPortFreeForServer перевіряє порт.
func (a *API) CheckPortFreeForServer(serverID string, port int) CheckPortResult {
	return CheckPortFree(port, a.store.LoadAll(), serverID, a.manager.IsRunning)
}

// ScanFreePortAPI шукає вільний порт.
func (a *API) ScanFreePortAPI(preferred int) int {
	return ScanFreePort(preferred, a.store.LoadAll(), "", a.manager.IsRunning)
}

// CheckRAMAPI перевіряє RAM.
func (a *API) CheckRAMAPI(ramMB int) CheckRAMResult {
	return CheckRAM(ramMB, a.getUsedRAM())
}

// GetServerProperties читає server.properties.
func (a *API) GetServerProperties(id string) (PropertiesDoc, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return PropertiesDoc{}, err
	}
	return ReadServerPropertiesForVersion(srv.Dir, srv.MCVersion)
}

// SaveServerProperties зберігає зміни server.properties.
func (a *API) SaveServerProperties(id string, updates []PropUpdate) error {
	srv, err := a.store.Get(id)
	if err != nil {
		return err
	}

	if err := WriteServerPropertiesForVersion(srv.Dir, srv.MCVersion, updates); err != nil {
		return err
	}

	for _, u := range updates {
		if u.Key == "server-port" {
			var p int
			n, _ := fmt.Sscanf(u.Value, "%d", &p)
			if n == 1 && p > 0 {
				srv.Port = p
				_ = a.store.Save(srv)
				a.SyncNetworksFor(id)
			}
		}
	}
	return nil
}

// SetServerIconAPI встановлює іконку сервера.
func (a *API) SetServerIconAPI(id string, imageDataBase64 string) (string, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return "", err
	}
	return SetServerIcon(srv.Dir, imageDataBase64)
}

// GetServerIconAPI отримує іконку сервера.
func (a *API) GetServerIconAPI(id string) (string, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return "", err
	}
	return GetServerIcon(srv.Dir)
}

// ResetServerIconAPI видаляє server-icon.png (сервер повертається до стандартної іконки Mojang / іконки ядра).
func (a *API) ResetServerIconAPI(id string) error {
	srv, err := a.store.Get(id)
	if err != nil {
		return err
	}
	return ResetServerIcon(srv.Dir)
}

// SetLauncherIconAPI встановлює іконку лаунчера (картка/сайдбар/списки в UI) з локального файлу.
func (a *API) SetLauncherIconAPI(id, srcPath string) (ServerView, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return ServerView{}, err
	}
	rel, err := SetLauncherIcon(srv.Dir, srcPath)
	if err != nil {
		return ServerView{}, err
	}
	srv.LauncherIconPath = rel
	srv.Icon = ""
	if err := a.store.Save(srv); err != nil {
		return ServerView{}, err
	}
	return a.toView(srv), nil
}

// GetLauncherIconAPI отримує іконку лаунчера як data URL.
func (a *API) GetLauncherIconAPI(id string) (string, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return "", err
	}
	return GetLauncherIcon(srv.Dir, srv.LauncherIconPath)
}

// ResetLauncherIconAPI видаляє іконку лаунчера (пресет/іконка ядра повертаються як fallback у UI).
func (a *API) ResetLauncherIconAPI(id string) (ServerView, error) {
	srv, err := a.store.Get(id)
	if err != nil {
		return ServerView{}, err
	}
	_ = ResetLauncherIcon(srv.Dir)
	srv.LauncherIconPath = ""
	if err := a.store.Save(srv); err != nil {
		return ServerView{}, err
	}
	return a.toView(srv), nil
}

// GetServerStats повертає live-статистику сервера (RAM, CPU, гравці, uptime).
func (a *API) GetServerStats(id string) LiveStats {
	return GetStats(id)
}

// HasRunningServers повертає true, якщо хоча б один сервер запущено.
func (a *API) HasRunningServers() bool {
	a.manager.mu.RLock()
	defer a.manager.mu.RUnlock()
	return len(a.manager.running) > 0
}

// RunningServerIDs — запущені сервери (для вікна зупинки при виході).
func (a *API) RunningServerIDs() []string {
	return a.manager.RunningIDs()
}

// StopAllServers зупиняє всі запущені сервери (graceful).
func (a *API) StopAllServers() {
	a.manager.StopAll()
}

func (a *API) toView(srv *Server) ServerView {
	status := a.manager.GetStatus(srv.ID)
	iconData, _ := GetServerIcon(srv.Dir)
	launcherIcon, _ := GetLauncherIcon(srv.Dir, srv.LauncherIconPath)
	javaPath, _ := FindJavaPath(srv.JavaMajor)
	javaInstalled := javaPath != ""

	return ServerView{
		ID:               srv.ID,
		Name:             srv.Name,
		Dir:              srv.Dir,
		Core:             srv.Core,
		CoreLabel:        CoreLabel(srv.Core),
		MCVersion:        srv.MCVersion,
		LoaderVer:        srv.LoaderVer,
		JavaMajor:        srv.JavaMajor,
		JavaInstalled:    javaInstalled,
		CoreInstalled:    CoreInstalled(srv),
		RAMMB:            srv.RAMMB,
		Port:             srv.Port,
		JvmArgs:          srv.JvmArgs,
		ProgramArgs:      srv.ProgramArgs,
		Notes:            srv.Notes,
		Status:           status.Status,
		PID:              status.PID,
		UptimeSec:        status.UptimeSec,
		ExitCode:         status.ExitCode,
		Recovered:        status.Recovered,
		IconData:         iconData,
		Icon:             srv.Icon,
		LauncherIconData: launcherIcon,
		Color:            srv.Color,
		NetworkID:        srv.NetworkID,
		NetworkRole:      srv.NetworkRole,
		HasWorlds:        HasWorlds(srv.Core),
		HasMods:          HasMods(srv.Core),
		HasPlugins:       HasPlugins(srv.Core),
		LastError:        status.LastError,
		CreatedAt:        srv.CreatedAt,
		AutoBackup:       srv.AutoBackup,
		AutoStartP2P:     srv.AutoStartP2P,
		IdleStopMin:      srv.IdleStopMin,
		WakeOnJoin:       srv.WakeOnJoin,
	}
}

func (a *API) getUsedRAM() int {
	servers := a.store.LoadAll()
	total := 0
	for id, srv := range servers {
		if a.manager.IsRunning(id) {
			total += srv.RAMMB
		}
	}
	return total
}

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	var buf []byte
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			buf = append(buf, byte(c))
		}
	}
	if len(buf) == 0 {
		return "server"
	}
	return string(buf)
}

// SetBackupProgressCallback встановлює отримувача подій прогресу бекапів.
func (a *API) SetBackupProgressCallback(fn func(serverID string, p BackupProgress)) {
	a.backupMu.Lock()
	a.backupProgress = fn
	a.backupMu.Unlock()
}

func (a *API) notifyBackupProgress(serverID string, p BackupProgress) {
	a.backupMu.RLock()
	fn := a.backupProgress
	a.backupMu.RUnlock()
	if fn != nil {
		fn(serverID, p)
	}
}

// SetWorldImportProgressCallback встановлює отримувача подій прогресу імпорту світів.
func (a *API) SetWorldImportProgressCallback(fn func(serverID string, p WorldImportProgress)) {
	a.backupMu.Lock()
	a.importProgress = fn
	a.backupMu.Unlock()
}

func (a *API) notifyImportProgress(serverID string, p WorldImportProgress) {
	a.backupMu.RLock()
	fn := a.importProgress
	a.backupMu.RUnlock()
	if fn != nil {
		fn(serverID, p)
	}
}

// PreviewWorldImport — що знайдено в zip/теці (level.dat, розмір, запропонована назва).
func (a *API) PreviewWorldImport(serverID, srcPath string) (WorldImportPreview, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return WorldImportPreview{}, err
	}
	return PreviewWorldImport(srv.Dir, srcPath)
}

// ImportWorld імпортує світ із zip/теки під назвою name.
func (a *API) ImportWorld(serverID, srcPath, name string) (WorldInfo, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return WorldInfo{}, err
	}
	mu := a.backupLock(serverID)
	mu.Lock()
	defer mu.Unlock()

	report := func(p WorldImportProgress) {
		p.World = name
		a.notifyImportProgress(serverID, p)
	}
	report(WorldImportProgress{Stage: "importing", Percent: -1, Message: "Підготовка…"})
	lastPct := -1
	w, err := ImportWorld(srv.Dir, srcPath, name, func(done, total int) {
		pct := -1
		if total > 0 {
			pct = done * 100 / total
		}
		if pct == lastPct {
			return
		}
		lastPct = pct
		report(WorldImportProgress{Stage: "importing", Files: total, Done: done, Percent: pct,
			Message: fmt.Sprintf("Імпорт… %d/%d", done, total)})
	})
	if err != nil {
		report(WorldImportProgress{Stage: "error", Percent: -1, Error: err.Error()})
		return WorldInfo{}, err
	}
	report(WorldImportProgress{Stage: "done", Percent: 100, Message: "Світ імпортовано"})
	return w, nil
}

// SetActiveWorld робить світ активним: пише level-name у server.properties.
func (a *API) SetActiveWorld(serverID, worldName string) error {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	found := false
	for _, w := range ListWorlds(srv.Dir) {
		if w.Name == worldName {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("світ «%s» не знайдено на сервері", worldName)
	}
	return WriteServerPropertiesForVersion(srv.Dir, srv.MCVersion, []PropUpdate{{Key: "level-name", Value: worldName}})
}

// backupLock повертає м'ютекс сервера для створення бекапів.
func (a *API) backupLock(serverID string) *sync.Mutex {
	a.backupLocksMu.Lock()
	defer a.backupLocksMu.Unlock()
	if a.backupLocks == nil {
		a.backupLocks = make(map[string]*sync.Mutex)
	}
	mu, ok := a.backupLocks[serverID]
	if !ok {
		mu = &sync.Mutex{}
		a.backupLocks[serverID] = mu
	}
	return mu
}

func (a *API) ListWorlds(serverID string) ([]WorldInfo, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return nil, err
	}
	return ListWorlds(srv.Dir), nil
}

// CreateWorldBackup — ручний бекап світу (кнопка у вкладці «Світи»).
func (a *API) CreateWorldBackup(serverID, worldName string) (string, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return "", err
	}
	mu := a.backupLock(serverID)
	mu.Lock()
	defer mu.Unlock()
	return CreateBackupWithProgress(srv.Dir, worldName, "", false, func(p BackupProgress) {
		a.notifyBackupProgress(serverID, p)
	})
}

func (a *API) ListWorldBackups(serverID, worldName string) ([]BackupInfo, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return nil, err
	}
	return ListBackups(srv.Dir, worldName, ""), nil
}

// RestoreWorldBackup відновлює світ з бекапу.
func (a *API) RestoreWorldBackup(serverID, worldName, backupID string) error {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	if a.manager.IsRunning(serverID) {
		return fmt.Errorf("зупиніть сервер перед відновленням світу з бекапу")
	}
	return RestoreBackup(srv.Dir, worldName, "", backupID)
}

// DeleteWorldBackup видаляє бекап.
func (a *API) DeleteWorldBackup(serverID, worldName, backupID string) error {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	return DeleteBackupForServer(srv.Dir, backupID)
}

// OnlinePlayers — хто зараз на сервері (нік + час входу).
func (a *API) OnlinePlayers(serverID string) []PlayerPresence {
	return ListOnlinePlayers(serverID)
}

// AddServerModFile зберігає jar-файл (base64 від input[type=file] UI) у теку mods/ або plugins/ сервера.
func (a *API) AddServerModFile(serverID, kind, fileName, dataBase64 string) error {
	if kind != "mods" && kind != "plugins" {
		return fmt.Errorf("невідомий тип контенту: %s (очікували mods|plugins)", kind)
	}
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	if err := serverContentLockedErr(srv, kind, ""); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(fileName), ".jar") {
		return fmt.Errorf("дозволені лише .jar файли")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataBase64, "data:application/octet-stream;base64,"))
	if err != nil {
		if idx := strings.Index(dataBase64, ","); idx > 0 {
			raw, err = base64.StdEncoding.DecodeString(dataBase64[idx+1:])
		}
	}
	if err != nil {
		return fmt.Errorf("декодування файлу: %w", err)
	}
	if len(raw) == 0 {
		return fmt.Errorf("файл порожній")
	}

	dir := filepath.Join(srv.Dir, kind)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("створення теки %s: %w", kind, err)
	}
	safe := filepath.Base(fileName)
	if safe == "." || safe == string(filepath.Separator) || safe == "" {
		return fmt.Errorf("некоректне ім'я файлу")
	}
	return os.WriteFile(filepath.Join(dir, safe), raw, 0644)
}

func (a *API) ListServerMods(serverID string) ([]model.ModEntry, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return nil, err
	}
	mods := ListServerMods(srv.Dir)
	annotateModEntries(sourceStoreFor(srv, modsource.NameMods), mods)
	return mods, nil
}

// withEditableContent перевіряє, що файл контенту сервера можна змінювати, і викликає fn для теки сервера.
func (a *API) withEditableContent(serverID, kind, fileName string, fn func(dir, fileName string) error) error {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	if err := serverContentLockedErr(srv, kind, fileName); err != nil {
		return err
	}
	return fn(srv.Dir, fileName)
}

func (a *API) ToggleServerMod(serverID, fileName string) error {
	return a.withToggleableContent(serverID, fileName, ToggleServerMod)
}

func (a *API) DeleteServerMod(serverID, fileName string) error {
	return a.withDeletableContent(serverID, modsource.NameMods, fileName, DeleteServerMod)
}

// withToggleableContent — вимикати можна й моди з джерела: синхронізація лишає їх вимкненими.
func (a *API) withToggleableContent(serverID, fileName string, fn func(dir, fileName string) error) error {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	return fn(srv.Dir, fileName)
}

// withDeletableContent — видалення мода з файлового джерела відкріплює джерело разом із копією.
func (a *API) withDeletableContent(serverID, kind, fileName string, fn func(dir, fileName string) error) error {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	if ok, err := sourceStoreFor(srv, kind).UnlinkByFile(fileName, contentDirOf(srv, kind)); ok || err != nil {
		return err
	}
	return a.withEditableContent(serverID, kind, fileName, fn)
}

func (a *API) ListServerPlugins(serverID string) ([]ServerPluginInfo, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return nil, err
	}
	plugins := ListServerPlugins(srv.Dir)
	annotatePluginInfos(sourceStoreFor(srv, modsource.NamePlugins), plugins)
	return plugins, nil
}

func (a *API) ToggleServerPlugin(serverID, fileName string) error {
	return a.withToggleableContent(serverID, fileName, ToggleServerPlugin)
}

func (a *API) DeleteServerPlugin(serverID, fileName string) error {
	return a.withDeletableContent(serverID, modsource.NamePlugins, fileName, DeleteServerPlugin)
}

func (a *API) AnalyzeServerCrash(serverID string) (CrashAnalysis, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return CrashAnalysis{}, err
	}
	var lines []string
	for _, l := range a.manager.GetServerConsoleSnapshot(serverID) {
		lines = append(lines, l.Text)
	}
	if len(lines) > 1500 {
		lines = lines[len(lines)-1500:]
	}
	return AnalyzeServer(srv, lines), nil
}

// ServerAIContext — дані сервера для ШІ-пояснення збою.
func (a *API) ServerAIContext(serverID string) (core, mcVersion, loaderVer string, mods []string) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return "", "", "", nil
	}
	for _, m := range ListServerMods(srv.Dir) {
		mods = append(mods, m.FileName)
	}
	return srv.Core, srv.MCVersion, srv.LoaderVer, mods
}

func (a *API) HasCrashReport(serverID string) bool {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return false
	}
	return HasCrashReport(srv.Dir)
}

func (a *API) GetPackServerLinks(packID string) []PackServerLink {
	store := NewPackLinkStore(a.store.dataDir)
	return store.GetLinksForPack(packID)
}

// GetServerPackLinks — збірки, з якими запускається сервер.
func (a *API) GetServerPackLinks(serverID string) []PackServerLink {
	store := NewPackLinkStore(a.store.dataDir)
	return store.GetLinksForServer(serverID)
}

// SavePackServerLink додає або оновлює один зв'язок збірка ↔ сервер.
func (a *API) SavePackServerLink(link PackServerLink) error {
	if link.PackID == "" || link.ServerID == "" {
		return fmt.Errorf("оберіть збірку і сервер")
	}
	srv, err := a.store.Get(link.ServerID)
	if err != nil {
		return err
	}
	link.ServerName = srv.Name
	link.ServerAddr = FormatServerAddress(srv)
	return NewPackLinkStore(a.store.dataDir).AddLink(link)
}

// RemovePackServerLink прибирає зв'язок збірка ↔ сервер.
func (a *API) RemovePackServerLink(packID, serverID string) error {
	return NewPackLinkStore(a.store.dataDir).RemoveLink(packID, serverID)
}

func (a *API) SetPackServerLinks(packID string, links []PackServerLink) error {
	store := NewPackLinkStore(a.store.dataDir)
	for _, l := range store.GetLinksForPack(packID) {
		store.RemoveLink(packID, l.ServerID)
	}
	for _, l := range links {
		l.PackID = packID
		store.AddLink(l)
	}
	return nil
}
