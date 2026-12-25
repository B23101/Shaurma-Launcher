package model

import "shaurma-launcher-backend/internal/builds"

// ConsoleLine — один рядок логу гри, збережений у кільцевому буфері консолі.
type ConsoleLine struct {
	ID    uint64 `json:"id"`
	Time  string `json:"time"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

type ConsoleAccountInfo struct {
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
	Uuid        string `json:"uuid"`
	Licensed    bool   `json:"licensed"`
	Running     bool   `json:"running"`
}

// ConsoleContext — відомості про збірку, до якої прив'язана консоль.
type ConsoleContext struct {
	InstanceID    string               `json:"instanceId"`
	Name          string               `json:"name"`
	MCVersion     string               `json:"mcVersion"`
	Loader        string               `json:"loader"`
	Running       bool                 `json:"running"`
	RAMMB         int                  `json:"ramMb"`
	IconURL       string               `json:"iconUrl,omitempty"`
	Icon          string               `json:"icon,omitempty"`
	Color         string               `json:"color,omitempty"`
	Active        bool                 `json:"active"`
	Status        string               `json:"status,omitempty"`
	Progress      *builds.Progress     `json:"progress,omitempty"`
	AccountID     string               `json:"accountId,omitempty"`
	AccountName   string               `json:"accountName,omitempty"`
	Accounts      []ConsoleAccountInfo `json:"accounts,omitempty"`
	Launching     bool                 `json:"launching,omitempty"`
	LaunchStage   string               `json:"launchStage,omitempty"`
	LaunchMessage string               `json:"launchMessage,omitempty"`
	LaunchPercent int                  `json:"launchPercent,omitempty"`

	Crashed      bool         `json:"crashed,omitempty"`
	LastExitCode int          `json:"lastExitCode,omitempty"`
	Diagnosis    *AIDiagnosis `json:"diagnosis,omitempty"`
}

// AIRecommendedAction — структурована рекомендація дії від AI-аналізу крашу.
type AIRecommendedAction struct {
	Type           string `json:"type"`
	TargetMod      string `json:"targetMod"`
	DependencyName string `json:"dependencyName"`
	SuggestedRamMB int    `json:"suggestedRamMb"`
}

// Типи проблеми, які визначає сам Gemini (поля Kind у AIResult/AIDiagnosis).
const (
	AIKindMissingDependency = "MISSING_DEPENDENCY"
	AIKindModConflict       = "MOD_CONFLICT"
	AIKindSingleModError    = "SINGLE_MOD_ERROR"
	AIKindEnvCorruption     = "ENV_CORRUPTION"
	AIKindJavaVersion       = "JAVA_VERSION"
	AIKindUnknown           = "UNKNOWN"
)

// AIResult — відповідь Gemini (вже розпарсена, без markdown-обгортки).
type AIResult struct {
	Kind              string              `json:"kind"`
	Cause             string              `json:"cause"`
	Explanation       string              `json:"explanation"`
	Steps             []string            `json:"steps"`
	Facts             []string            `json:"facts"`
	Actionable        bool                `json:"actionable"`
	RecommendedAction AIRecommendedAction `json:"recommendedAction"`
	CopyText          string              `json:"copyText"`
	Model             string              `json:"model"`
}

// AIDiagnosis — результат аналізу крашу.
type AIDiagnosis struct {
	Kind            string `json:"kind"`
	CrashReportFile string `json:"crashReportFile"`
	CurrentRAMMB    int    `json:"currentRamMb"`

	RawLogText string `json:"rawLogText,omitempty"`

	AIEnabled   bool      `json:"aiEnabled"`
	AIAvailable bool      `json:"aiAvailable"`
	AIError     string    `json:"aiError,omitempty"`
	AIResult    *AIResult `json:"aiResult,omitempty"`
}

// AIFixResult — результат застосування рекомендованої AI дії (ApplyAIFix).
type AIFixResult struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	ProjectURL  string `json:"projectUrl,omitempty"`
	Source      string `json:"source,omitempty"`
	InstalledTo string `json:"installedTo,omitempty"`
}

// DependencyResult — результат пошуку/завантаження залежності (Modrinth).
type DependencyResult struct {
	Success     bool   `json:"success"`
	Source      string `json:"source"`
	Message     string `json:"message"`
	ProjectURL  string `json:"projectUrl,omitempty"`
	InstalledTo string `json:"installedTo,omitempty"`
}
