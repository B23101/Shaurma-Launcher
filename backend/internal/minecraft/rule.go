package minecraft

import "encoding/json"

// Rule представляє правило активації бібліотеки з Mojang version.json.
type Rule struct {
	Action string `json:"action"`

	OS *RuleOS `json:"os,omitempty"`

	Features map[string]bool `json:"features,omitempty"`
}

// RuleOS представляє умову по операційній системі.
type RuleOS struct {
	Name string `json:"name,omitempty"`

	Version string `json:"version,omitempty"`

	Arch string `json:"arch,omitempty"`
}

// RuleAction представляє результат застосування правила.
type RuleAction int

const (
	RuleAllow RuleAction = iota

	RuleDisallow

	RuleDefer
)

// Apply застосовує правило до RuntimeContext і повертає дію.
func (r *Rule) Apply(ctx *RuntimeContext) RuleAction {
	if r.OS != nil && r.OS.Name != "" {
		if !ctx.ClassifierMatches(r.OS.Name) {
			return RuleDefer
		}
	}

	switch r.Action {
	case "allow":
		return RuleAllow
	case "disallow":
		return RuleDisallow
	default:
		return RuleDefer
	}
}

// ApplyRules застосовує масив правил і повертає фінальний результат.
func ApplyRules(rules []Rule, ctx *RuntimeContext) bool {
	if len(rules) == 0 {
		return true
	}

	result := RuleDisallow

	for _, rule := range rules {
		action := rule.Apply(ctx)

		if action != RuleDefer {
			result = action
		}
	}

	return result == RuleAllow
}

// ParseRules парсить масив правил з JSON.
func ParseRules(data []byte) ([]Rule, error) {
	var rules []Rule
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}
