// Package autorepair — авто-починка збірки після краху або невдалого запуску.
package autorepair

import "time"

// Account — мінімум відомостей про акаунт для діагностики входу.
type Account struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Licensed bool   `json:"licensed"`
	Active   bool   `json:"active"`
}

// Input — усе, що рушій має знати про збірку й запуск.
type Input struct {
	Lines    []string
	Error    string
	ExitCode *int

	GameDir string

	Loader           string
	MinecraftVersion string
	LoaderVersion    string

	Since       time.Time
	CrashReport *string
	LastSuccess time.Time

	EffectiveRAMMB   int
	TotalRAMMB       int
	RecommendedRAMMB int

	JavaPath        string
	CustomJVM       bool
	JVMArgs         string
	DedicatedGPU    bool
	CanUpdateLoader bool

	Accounts         []Account
	CurrentAccountID string

	Muted []string
}

// Fix — одна дія, що усуває проблему.
type Fix struct {
	ID          string         `json:"id"`
	Action      string         `json:"action"`
	Label       string         `json:"label"`
	Steps       []string       `json:"steps"`
	Params      map[string]any `json:"params"`
	Recommended bool           `json:"recommended"`
}

// Issue — одна знайдена проблема.
type Issue struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Evidence []string `json:"evidence"`
	Fixes    []Fix    `json:"fixes"`
	Manual   string   `json:"manual"`
}

// Report — результат діагностики.
type Report struct {
	ExitCode    *int     `json:"exitCode"`
	Issues      []Issue  `json:"issues"`
	MutedIssues []string `json:"mutedIssues"`
}

// FixResult — підсумок застосування одного лагодження.
type FixResult struct {
	ID         string `json:"id"`
	OK         bool   `json:"ok"`
	Message    string `json:"message"`
	NeedsLogin bool   `json:"needsLogin,omitempty"`
}
