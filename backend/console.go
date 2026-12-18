package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/model"
)

// GetConsoleSnapshot повертає весь вміст кільцевого буфера консолі.
func (a *App) GetConsoleSnapshot(buildID string) []model.ConsoleLine {
	if b := a.consoleBufferFor(buildID); b != nil {
		return b.Snapshot()
	}
	return []model.ConsoleLine{}
}

func (a *App) GetConsolePage(buildID string, offset, limit int, level, query string, after uint64) console.Page {
	if b := a.consoleBufferFor(buildID); b != nil {
		return b.Page(offset, limit, level, query, after)
	}
	return console.NewBuffer(1).Page(offset, limit, level, query, after)
}

func (a *App) consoleBufferFor(buildID string) *console.Buffer {
	if buildID != "" {
		accID := ""
		a.consoleBufMu.Lock()
		if a.consoleCurKey.buildID == buildID && a.consoleCurKey.accountID != "" {
			accID = a.consoleCurKey.accountID
		}
		a.consoleBufMu.Unlock()
		if accID == "" {
			accID = a.cfg.ActiveAccount().ID
		}
		if accID != "" {
			a.consoleBufMu.Lock()
			b, ok := a.consoleBufs[consoleKey{accountID: accID, buildID: buildID}]
			if !ok {
				max := 10000
				if s := a.cfg.GetSettings(); s.ConsoleMaxLines > 0 {
					max = s.ConsoleMaxLines
				}
				b = console.NewBuffer(max)
				a.consoleBufs[consoleKey{accountID: accID, buildID: buildID}] = b
			}
			a.consoleBufMu.Unlock()
			return b
		}
	}
	buf := a.activeConsoleBuf()
	if buf == nil {
		return nil
	}
	return buf
}

// ClearConsoleBuffer очищає буфер консолі (кнопка «Очистити»).
func (a *App) ClearConsoleBuffer(buildID string) {
	if buildID != "" {
		acc := a.cfg.ActiveAccount()
		if acc.ID != "" {
			a.consoleBufMu.Lock()
			if b, ok := a.consoleBufs[consoleKey{accountID: acc.ID, buildID: buildID}]; ok {
				b.Clear()
			}
			a.consoleBufMu.Unlock()
		}
		a.consoleDiagMu.Lock()
		delete(a.consoleExit, buildID)
		delete(a.consoleDiag, buildID)
		a.consoleDiagMu.Unlock()
	} else {
		if buf := a.activeConsoleBuf(); buf != nil {
			buf.Clear()
		}
		a.consoleDiagMu.Lock()
		delete(a.consoleExit, a.consoleCurKey.buildID)
		delete(a.consoleDiag, a.consoleCurKey.buildID)
		a.consoleDiagMu.Unlock()
	}
	a.emit("console:cleared", buildID)
}

// GetConsoleContext повертає відомості про збірку, до якої прив'язана консоль.
func (a *App) GetConsoleContext(instanceID string) model.ConsoleContext {
	if instanceID == "" {
		instanceID = a.activeInstanceID
	}
	if instanceID == "" {
		instanceID = a.lastInstanceID
	}
	active := instanceID == a.activeInstanceID
	accID := ""
	a.consoleBufMu.Lock()
	if a.consoleCurKey.buildID == instanceID && a.consoleCurKey.accountID != "" {
		accID = a.consoleCurKey.accountID
	}
	a.consoleBufMu.Unlock()
	if accID == "" {
		accID = a.cfg.ActiveAccount().ID
	}
	acc := a.accountByID(accID)

	running := false
	if acc.ID != "" && instanceID != "" {
		running = a.sessionsM.IsRunning(acc.ID, instanceID)
	}
	ctx := model.ConsoleContext{
		InstanceID:  instanceID,
		Running:     running,
		AccountID:   acc.ID,
		AccountName: acc.Username,
	}
	if instanceID != "" {
		name, mcVersion, loader := a.packMeta(instanceID)
		if name != "" {
			ctx.Name = name
			ctx.MCVersion = mcVersion
			ctx.Loader = loader
		}
		iconURL, icon, color := a.packIconMeta(instanceID)
		ctx.IconURL = iconURL
		ctx.Icon = icon
		ctx.Color = color
	}
	ctx.RAMMB = a.effectiveRAM(instanceID)
	if instanceID != "" {
		a.consoleDiagMu.Lock()
		ctx.LastExitCode = a.consoleExit[instanceID]
		ctx.Crashed = a.consoleExit[instanceID] != 0
		if d, ok := a.consoleDiag[instanceID]; ok {
			cp := d
			ctx.Diagnosis = &cp
		}
		a.consoleDiagMu.Unlock()
	}
	if instanceID != "" {
		status, progress := a.packStatus(instanceID)
		ctx.Status = string(status)
		ctx.Progress = progress

		a.launchStateMu.Lock()
		lp, ok := a.launchState[instanceID]
		a.launchStateMu.Unlock()
		if ok && !lp.Done {
			ctx.Launching = true
			ctx.LaunchStage = string(lp.Stage)
			ctx.LaunchMessage = lp.Message
			ctx.LaunchPercent = lp.Percent
		}
	}
	ctx.Accounts = a.GetConsoleAccounts(instanceID)
	ctx.Active = active || running || (instanceID != "" && a.isLaunchTracked(instanceID))
	return ctx
}

// packStatus повертає реальний стан файлів збірки + активний прогрес.
func (a *App) packStatus(instanceID string) (builds.Status, *builds.Progress) {
	a.dlTransientMu.Lock()
	p, syncing := a.dlTransient[instanceID]
	a.dlTransientMu.Unlock()
	if syncing {
		_, installed := a.buildsReg.Get(instanceID)
		if installed {
			return builds.StatusUpdating, p
		}
		return builds.StatusDownloading, p
	}

	entry, installed := a.buildsReg.Get(instanceID)
	if !installed {
		return builds.StatusNotInstalled, nil
	}

	if src, info, ok := a.findPackSource(instanceID); ok {
		return src.fileStatus(info, entry.InstalledVersion), nil
	}
	return builds.StatusReady, nil
}

// accountByID повертає акаунт за ID (порожній, якщо не знайдено).
func (a *App) accountByID(id string) model.Account {
	for _, acc := range a.cfg.GetAccounts() {
		if acc.ID == id {
			return acc
		}
	}
	return model.Account{}
}

// GetConsoleAccounts повертає список акаунтів, що мають лог/запуск для вказаної збірки.
func (a *App) GetConsoleAccounts(buildID string) []model.ConsoleAccountInfo {
	var out []model.ConsoleAccountInfo
	for _, acc := range a.cfg.GetAccounts() {
		hasBuf := false
		a.consoleBufMu.Lock()
		_, hasBuf = a.consoleBufs[consoleKey{accountID: acc.ID, buildID: buildID}]
		a.consoleBufMu.Unlock()
		running := buildID != "" && a.sessionsM.IsRunning(acc.ID, buildID)
		if !hasBuf && !running {
			continue
		}
		out = append(out, model.ConsoleAccountInfo{
			AccountID:   acc.ID,
			AccountName: acc.Username,
			Uuid:        acc.UUID,
			Licensed:    acc.IsLicensed,
			Running:     running,
		})
	}
	return out
}

// SwitchConsoleAccount перемикає консоль на лог конкретного акаунта для збірки (перемикач у консолі).
func (a *App) SwitchConsoleAccount(accountID, buildID string) {
	if accountID == "" {
		accountID = a.cfg.ActiveAccount().ID
	}
	if accountID == "" || buildID == "" {
		return
	}
	a.consoleBufFor(accountID, buildID)
	a.emit("console:focus", buildID)
}

// effectiveRAM повертає поточний ефективний RAM збірки.
func (a *App) effectiveRAM(instanceID string) int {
	s := a.cfg.GetSettings()
	ram := s.MaxRAM
	if instanceID != "" {
		icfg := a.cfg.GetInstanceConfig(instanceID)
		if cp := a.customPackOrNil(instanceID); cp != nil && cp.UseCustomRAM && cp.MaxRAMMB > 0 {
			return intOverride(cp.MaxRAMMB, icfg.MaxRAMOverride)
		}
		ram = intOverride(s.MaxRAM, icfg.MaxRAMOverride)
	}
	return ram
}

// AnalyzeCrash — головний метод «розумної консолі».
func (a *App) AnalyzeCrash(instanceID string) model.AIDiagnosis {
	s := a.cfg.GetSettings()

	a.consoleDiagMu.Lock()
	if at, ok := a.consoleDiagAt[instanceID]; ok && time.Since(at) < 30*time.Second {
		if d, ok2 := a.consoleDiag[instanceID]; ok2 {
			cp := d
			a.consoleDiagMu.Unlock()
			return cp
		}
	}
	a.consoleDiagMu.Unlock()

	buf := a.buildConsoleBuf(instanceID)
	var recent []model.ConsoleLine
	if buf != nil {
		recent = buf.Recent(400)
	}

	res := model.AIDiagnosis{
		AIEnabled:       s.ConsoleAI,
		CurrentRAMMB:    a.effectiveRAM(instanceID),
		Kind:            model.AIKindUnknown,
		CrashReportFile: findCrashReportFile(recent),
	}

	logWindow := a.logWindowForAI(instanceID, res.CrashReportFile)
	res.RawLogText = logWindow

	if !s.ConsoleAI {
		a.storeConsoleDiag(instanceID, res)
		return res
	}

	_, mcVersion, loader, loaderVersion := a.packDeepMeta(instanceID)
	ctx := ai.CrashContext{
		LogWindow:        logWindow,
		MCVersion:        mcVersion,
		Loader:           loader,
		LoaderVersion:    loaderVersion,
		Mods:             a.instanceMods(instanceID),
		AvailableActions: []string{"increase_ram", "disable_mod", "download_dependency", "repair", "none"},
		HasCrashReport:   res.CrashReportFile != "",
		HasErrorLines:    consoleHasErrors(recent),
		Private:          a.aiPrivateValues(),
	}

	aiRes, aiModel, err := a.analyzeCrashFirst(context.Background(), s.Language, ctx)
	if err != nil {
		res.AIAvailable = false
		res.AIError = err.Error()
		a.storeConsoleDiag(instanceID, res)
		return res
	}
	res.AIAvailable = true
	aiRes.Model = aiModel
	res.AIResult = &aiRes
	res.Kind = sanitizeAIKind(aiRes.Kind)
	a.storeConsoleDiag(instanceID, res)
	return res
}

// analyzeCrashFirst пробує безкоштовний Groq, потім Gemini (flash/lite, без платної pro-моделі).
func (a *App) analyzeCrashFirst(ctx context.Context, lang string, cc ai.CrashContext) (model.AIResult, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	if a.groqAPIKeyResolved() != "" {
		gc := a.groqClient()
		if res, err := gc.AnalyzeCrash(ctx, lang, cc); err == nil && res.Kind != "" {
			return res, "groq (" + gc.ModelName() + ")", nil
		}
	}
	res, err := a.aiClient().AnalyzeCrash(ctx, lang, cc)
	if err != nil {
		return model.AIResult{}, "", err
	}
	return res, res.Model, nil
}

// storeConsoleDiag зберігає діагноз на бекенді (з часом для TTL-дедупу) і шле подію console:ai з buildID.
func (a *App) storeConsoleDiag(instanceID string, d model.AIDiagnosis) {
	a.consoleDiagMu.Lock()
	a.consoleDiag[instanceID] = d
	a.consoleDiagAt[instanceID] = time.Now()
	a.consoleDiagMu.Unlock()
	a.emit("console:ai", model.ConsoleAIEvent{BuildID: instanceID, Diagnosis: d})
}

// logWindowForAI готує дані для Gemini за правилом «є краш → crash report, немає → останні 50 рядків консолі».
func (a *App) logWindowForAI(instanceID, crashReportFile string) string {
	if crashReportFile != "" {
		if data, err := os.ReadFile(crashReportFile); err == nil && len(data) <= 1_000_000 {
			return string(data)
		}
	}
	buf := a.buildConsoleBuf(instanceID)
	if buf == nil {
		return ""
	}
	return lastNWarnError(buf.Recent(400), 50)
}

// instanceMods повертає список файлів модів (.jar) з теки mods/ збірки.
func (a *App) instanceMods(instanceID string) []string {
	if instanceID == "" {
		return nil
	}
	modsDir := filepath.Join(a.gameDir(instanceID), "mods")
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil
	}
	var mods []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".jar") {
			mods = append(mods, e.Name())
			if len(mods) >= 100 {
				break
			}
		}
	}
	return mods
}

// aiPrivateValues — точні значення, які не можна віддавати ШІ: ніки всіх акаунтів лаунчера.
func (a *App) aiPrivateValues() []string {
	var out []string
	for _, acc := range a.cfg.GetAccounts() {
		out = append(out, acc.Username)
	}
	return out
}

// consoleHasErrors повертає true, якщо серед рядків логу є хоча б один рівня ERROR (exception/fatal/crash тощо).
func consoleHasErrors(lines []model.ConsoleLine) bool {
	for _, l := range lines {
		if l.Level == console.LevelError {
			return true
		}
	}
	return false
}

// lastNWarnError повертає останні до n унікальних рядків рівня WARN/ERROR.
func lastNWarnError(lines []model.ConsoleLine, n int) string {
	var out []string
	seen := make(map[string]struct{})
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		l := lines[i]
		if l.Level != console.LevelWarn && l.Level != console.LevelError {
			continue
		}
		text := strings.TrimSpace(l.Text)
		if text == "" {
			continue
		}
		key := consoleLineDedupKey(text)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, text)
	}
	slices.Reverse(out)
	return strings.Join(out, "\n")
}

var consoleTS = regexp.MustCompile(`^\[\d{2}:\d{2}:\d{2}\]\s*`)

// consoleLineDedupKey нормалізує рядок логу для порівняння при дедупі.
func consoleLineDedupKey(text string) string {
	return consoleTS.ReplaceAllString(text, "")
}

// Маркери, за якими Minecraft пише у stdout/stderr шлях до crash-report файлу.
var (
	crashReportMarker         = regexp.MustCompile(`#@!@# Game crashed! Crash report saved to: #@!@#\s*(?P<path>.+)`)
	crashReportMarkerFallback = regexp.MustCompile(`(?i)crash report saved to:?\s*(?P<path>[^\r\n]+\.txt)`)
)

// findCrashReportFile шукає у рядках логу шлях до crash-report файлу.
func findCrashReportFile(lines []model.ConsoleLine) string {
	for _, l := range lines {
		if m := crashReportMarker.FindStringSubmatch(l.Text); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	for _, l := range lines {
		if m := crashReportMarkerFallback.FindStringSubmatch(l.Text); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

// sanitizeAIKind нормалізує тип проблеми, який повернув Gemini, до відомого набору; невідомі значення → UNKNOWN.
func sanitizeAIKind(k string) string {
	switch strings.ToUpper(strings.TrimSpace(k)) {
	case model.AIKindMissingDependency, model.AIKindModConflict,
		model.AIKindSingleModError, model.AIKindEnvCorruption,
		model.AIKindJavaVersion, model.AIKindUnknown:
		return strings.ToUpper(strings.TrimSpace(k))
	}
	return model.AIKindUnknown
}

// buildConsoleBuf повертає буфер консолі пари.
func (a *App) buildConsoleBuf(buildID string) *console.Buffer {
	if buildID == "" {
		return a.activeConsoleBuf()
	}
	acc := a.cfg.ActiveAccount()
	if acc.ID == "" {
		return nil
	}
	a.consoleBufMu.Lock()
	b, ok := a.consoleBufs[consoleKey{accountID: acc.ID, buildID: buildID}]
	a.consoleBufMu.Unlock()
	if ok && b != nil {
		return b
	}
	return a.activeConsoleBuf()
}

// ApplyAIFix застосовує рекомендовану AI дію до збірки.
func (a *App) ApplyAIFix(instanceID string, action model.AIRecommendedAction) model.AIFixResult {
	switch action.Type {
	case "increase_ram":
		if action.SuggestedRamMB <= 0 {
			return model.AIFixResult{Success: false, Message: "Немає рекомендованого значення RAM"}
		}
		icfg := a.cfg.GetInstanceConfig(instanceID)
		icfg.MaxRAMOverride = action.SuggestedRamMB
		if err := a.cfg.SaveInstanceConfig(icfg); err != nil {
			return model.AIFixResult{Success: false, Message: err.Error()}
		}
		if err := a.LaunchInstance(instanceID); err != nil {
			return model.AIFixResult{Success: false, Message: "RAM змінено, але не вдалось запустити гру: " + err.Error()}
		}
		return model.AIFixResult{Success: true, Message: fmt.Sprintf("RAM змінено на %d МБ, гру перезапущено.", action.SuggestedRamMB)}

	case "disable_mod":
		if action.TargetMod == "" {
			return model.AIFixResult{Success: false, Message: "Не вказано мод для вимкнення"}
		}
		modsDir := filepath.Join(a.gameDir(instanceID), "mods")
		if err := a.modMgr.ToggleMod(modsDir, action.TargetMod, false); err != nil {
			return model.AIFixResult{Success: false, Message: "Не вдалось вимкнути мод: " + err.Error()}
		}
		return model.AIFixResult{Success: true, Message: "Мод \"" + action.TargetMod + "\" вимкнено. Запустіть гру знову."}

	case "download_dependency":
		if action.DependencyName == "" {
			return model.AIFixResult{Success: false, Message: "Не вказано залежність"}
		}
		_, mcVersion, loader := a.packMeta(instanceID)
		if mcVersion == "" {
			return model.AIFixResult{Success: false, Message: "Збірку не знайдено"}
		}
		modsDir := filepath.Join(a.gameDir(instanceID), "mods")
		res := a.modrinth.ResolveDependency(action.DependencyName, mcVersion, loader, modsDir)
		return model.AIFixResult{
			Success:     res.Success,
			Message:     res.Message,
			ProjectURL:  res.ProjectURL,
			Source:      res.Source,
			InstalledTo: res.InstalledTo,
		}

	case "repair":
		kind, _ := a.packKind(instanceID)
		if err := a.RepairPack(instanceID); err != nil {
			return model.AIFixResult{Success: false, Message: "Не вдалось полагодити збірку: " + err.Error()}
		}
		if kind == "shaurma" {
			return model.AIFixResult{Success: true, Message: "Полагодження запущено: файли збірки перевіряються й оновлюються. Прогрес видно в панелі консолі."}
		}
		return model.AIFixResult{Success: true, Message: "Полагодження завершено: відсутні/пошкоджені файли гри та Java перевірено й завантажено заново. Спробуйте запустити гру знову."}

	default:
		return model.AIFixResult{Success: false, Message: "Немає дії для цього типу рекомендації"}
	}
}

// UploadConsoleLog вивантажує лог на mclo.gs.
func (a *App) UploadConsoleLog(text string) (string, error) {
	body := "content=" + url.QueryEscape(text)
	req, err := http.NewRequest("POST", "https://api.mclo.gs/1/log", strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("mclo.gs HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Success bool   `json:"success"`
		URL     string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	if !parsed.Success || parsed.URL == "" {
		return "", fmt.Errorf("mclo.gs: завантаження не вдалось")
	}
	return parsed.URL, nil
}

// SaveConsoleLog зберігає лог у .txt-файл — З діалогом вибору місця збереження (кнопка «Експортувати»).
func (a *App) SaveConsoleLog(text string) (string, error) {
	defaultName := "game-console-" + time.Now().Format("2006-01-02_15-04-05") + ".txt"
	path := bridgeDialogSaveFile("Зберегти лог консолі", defaultName, map[string][]string{
		"Текстовий файл (*.txt)": {"txt"},
	})
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".txt") {
		path += ".txt"
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		return "", err
	}
	return path, nil
}

// RevealPath відкриває Провідник із виділеним конкретним файлом/текою.
func (a *App) RevealPath(path string) error {
	if path == "" {
		return nil
	}
	// Якщо файлу вже немає (напр. джерело видалили) — відкриваємо його теку, а не «Документи».
	if _, err := os.Stat(path); err != nil {
		return openDirInExplorer(filepath.Dir(path))
	}
	return revealInExplorer(path)
}

// SetConsoleRAM змінює RAM збірки.
func (a *App) SetConsoleRAM(instanceID string, ramMB int) error {
	icfg := a.cfg.GetInstanceConfig(instanceID)
	icfg.MaxRAMOverride = ramMB
	return a.cfg.SaveInstanceConfig(icfg)
}

// aiClient — ліниво створюваний клієнт Gemini (ключ з env/файлу/дефолт).
func (a *App) aiClient() *ai.Client {
	s := a.cfg.GetSettings()
	if a.ai == nil || a.aiKey != s.ConsoleAIKey {
		a.ai = ai.NewClient(s.ConsoleAIKey, a.cfg.ConfigDir(), nil)
		a.aiKey = s.ConsoleAIKey
	}
	return a.ai
}

// consoleKey — унікальний ідентифікатор буфера консолі: (акаунт × збірка).
type consoleKey struct {
	accountID string
	buildID   string
}

// consoleBufFor повертає (створюючи за потреби) буфер консолі для пари (акаунт, збірка) і робить його поточним.
func (a *App) consoleBufFor(accountID, buildID string) *console.Buffer {
	a.consoleBufMu.Lock()
	defer a.consoleBufMu.Unlock()
	key := consoleKey{accountID: accountID, buildID: buildID}
	if b, ok := a.consoleBufs[key]; ok {
		a.consoleBuf = b
		a.consoleCurKey = key
		return b
	}
	max := 10000
	if s := a.cfg.GetSettings(); s.ConsoleMaxLines > 0 {
		max = s.ConsoleMaxLines
	}
	b := console.NewBuffer(max)
	a.consoleBufs[key] = b
	a.consoleBuf = b
	a.consoleCurKey = key
	return b
}

// activeConsoleBuf повертає поточний буфер консолі під м'ютексом.
func (a *App) activeConsoleBuf() *console.Buffer {
	a.consoleBufMu.Lock()
	defer a.consoleBufMu.Unlock()
	return a.consoleBuf
}
