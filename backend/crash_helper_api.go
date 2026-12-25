package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/servers"
)

const maxCrashReportBytes = 1_000_000

func readCrashReport(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > maxCrashReportBytes {
		return ""
	}
	return string(data)
}

// packCrashFindings — причини, які впізнали правила діагностики збірки.
func (a *App) packCrashFindings(packID string) []servers.Finding {
	report, err := a.DiagnosePack(packID)
	if err != nil {
		return nil
	}
	var out []servers.Finding
	for _, is := range report.Issues {
		// Загальні поради без причини лише плутали б пояснення.
		if slices.Contains([]string{"unknown_crash", "account", "graphics", "recent_mods"}, is.ID) {
			continue
		}
		f := servers.Finding{Title: is.Title, Detail: is.Detail, Evidence: is.Evidence}
		for _, fix := range is.Fixes {
			if len(fix.Steps) > 0 {
				f.Steps = fix.Steps
				break
			}
		}
		if is.Manual != "" {
			f.Steps = append(slices.Clone(f.Steps), is.Manual)
		}
		out = append(out, f)
	}
	return out
}

func findingText(f servers.Finding) string {
	text := f.Title
	if f.Detail != "" {
		text += "\n" + f.Detail
	}
	if len(f.Steps) > 0 {
		text += "\nЯк виправити: " + strings.Join(f.Steps, "; ")
	}
	if len(f.Evidence) > 0 {
		text += "\nУ журналі: " + strings.Join(f.Evidence[:min(3, len(f.Evidence))], " | ")
	}
	return text
}

// resultFromFindings складає пояснення з правил лаунчера, коли ШІ вимкнений, недоступний або не знайшов причини.
func resultFromFindings(findings []servers.Finding) *model.AIResult {
	if len(findings) == 0 {
		return nil
	}
	first := findings[0]
	res := &model.AIResult{
		Kind:              model.AIKindUnknown,
		Cause:             first.Title,
		Explanation:       first.Detail,
		Steps:             slices.Clone(first.Steps),
		Facts:             slices.Clone(first.Evidence[:min(3, len(first.Evidence))]),
		RecommendedAction: model.AIRecommendedAction{Type: "none"},
		CopyText:          strings.Join(append([]string{first.Title}, first.Evidence...), "\n"),
	}
	for _, f := range findings[1:] {
		res.Facts = append(res.Facts, f.Title)
	}
	return res
}

// explainCrash заповнює діагноз: спершу правила лаунчера, поверх них пояснення ШІ, якому ці правила передано як факти.
func (a *App) explainCrash(d *model.AIDiagnosis, findings []servers.Finding, cc ai.CrashContext) {
	s := a.cfg.GetSettings()
	d.AIEnabled = s.ConsoleAI
	d.Kind = model.AIKindUnknown
	d.AIResult = resultFromFindings(findings)
	if !s.ConsoleAI {
		return
	}
	for _, f := range findings {
		cc.Findings = append(cc.Findings, findingText(f))
	}
	cc.Private = a.aiPrivateValues()

	res, aiModel, err := a.analyzeCrashFirst(context.Background(), s.Language, cc)
	if err != nil {
		d.AIError = err.Error()
		return
	}
	d.AIAvailable = true
	res.Kind = sanitizeAIKind(res.Kind)
	if res.Kind == model.AIKindUnknown && d.AIResult != nil {
		return
	}
	checkAIAction(&res, cc)
	res.Model = aiModel
	d.AIResult = &res
	d.Kind = res.Kind
}

// checkAIAction прибирає кнопку, якої в цій консолі немає або яка веде до неіснуючого мода.
func checkAIAction(r *model.AIResult, cc ai.CrashContext) {
	act := &r.RecommendedAction
	ok := r.Actionable && act.Type != "none" && slices.Contains(cc.AvailableActions, act.Type)
	switch act.Type {
	case "disable_mod":
		i := slices.IndexFunc(cc.Mods, func(m string) bool { return strings.EqualFold(m, act.TargetMod) })
		if ok = ok && i >= 0; ok {
			act.TargetMod = cc.Mods[i]
		}
	case "download_dependency":
		ok = ok && strings.TrimSpace(act.DependencyName) != ""
	}
	if !ok {
		r.Actionable = false
		*act = model.AIRecommendedAction{Type: "none"}
	}
}

// DiagnoseServerCrash — діагноз сервера в тому самому вигляді, що й діагноз збірки.
func (a *App) DiagnoseServerCrash(serverID string) (model.AIDiagnosis, error) {
	res, err := a.srvAPI.AnalyzeServerCrash(serverID)
	if err != nil {
		return model.AIDiagnosis{}, err
	}
	return a.serverDiagnosis(serverID, res), nil
}

func (a *App) serverDiagnosis(serverID string, res servers.CrashAnalysis) model.AIDiagnosis {
	d := model.AIDiagnosis{
		AIEnabled:  a.cfg.GetSettings().ConsoleAI,
		Kind:       model.AIKindUnknown,
		RawLogText: res.LogText,
	}
	if !res.HasCrash {
		d.AIError = res.Error
		return d
	}
	if res.Report {
		d.CrashReportFile = res.FileName
	}
	if res.Healthy {
		d.AIResult = &model.AIResult{
			Kind: model.AIKindUnknown, Cause: res.Analysis,
			RecommendedAction: model.AIRecommendedAction{Type: "none"},
		}
		return d
	}
	core, mc, lv, mods := a.srvAPI.ServerAIContext(serverID)
	if view, err := a.srvAPI.GetServer(serverID); err == nil {
		d.CurrentRAMMB = view.RAMMB
	}
	a.explainCrash(&d, res.Findings(), ai.CrashContext{
		Server:           true,
		LogWindow:        res.LogText,
		MCVersion:        mc,
		Loader:           core,
		LoaderVersion:    lv,
		RAMMB:            d.CurrentRAMMB,
		Mods:             mods,
		AvailableActions: []string{"increase_ram", "disable_mod", "none"},
		HasCrashReport:   res.Report,
		HasErrorLines:    true,
	})
	if d.AIResult == nil {
		// Без ШІ й без відомої причини показуємо перше виключення, яке знайшли правила.
		d.AIResult = &model.AIResult{
			Kind: model.AIKindUnknown, Cause: res.Analysis,
			RecommendedAction: model.AIRecommendedAction{Type: "none"},
		}
	}
	return d
}

// ApplyServerAIFix виконує запропоновану дію на сервері; запускає його гравець сам.
func (a *App) ApplyServerAIFix(serverID string, action model.AIRecommendedAction) model.AIFixResult {
	fail := func(err error) model.AIFixResult { return model.AIFixResult{Message: err.Error()} }
	switch action.Type {
	case "increase_ram":
		if action.SuggestedRamMB <= 0 {
			return model.AIFixResult{Message: "Немає рекомендованого значення RAM"}
		}
		if _, err := a.SaveServerConfig(serverID, servers.ServerConfigPatch{RAMMB: &action.SuggestedRamMB}); err != nil {
			return fail(err)
		}
		return model.AIFixResult{Success: true, Message: "Пам'ять сервера змінено. Запустіть його знову."}
	case "disable_mod":
		if action.TargetMod == "" {
			return model.AIFixResult{Message: "Не вказано мод для вимкнення"}
		}
		if err := a.ToggleMod(modTargetServerMods+serverID, action.TargetMod, false); err != nil {
			return fail(err)
		}
		return model.AIFixResult{Success: true, Message: "Мод \"" + action.TargetMod + "\" вимкнено. Запустіть сервер знову."}
	}
	return model.AIFixResult{Message: "Немає дії для цього типу рекомендації"}
}

// crashDiagTTL — скільки повторний запит повертає той самий діагноз без нового звернення до ШІ.
const crashDiagTTL = 30 * time.Second
