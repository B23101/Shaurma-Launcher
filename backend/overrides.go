package main

// strOverride повертає override, якщо він непорожній, інакше base.
func strOverride(base, override string) string {
	if override != "" {
		return override
	}
	return base
}

// intOverride повертає override, якщо він > 0 (нуль = «не задано»), інакше base.
func intOverride(base, override int) int {
	if override > 0 {
		return override
	}
	return base
}

// boolPtrOverride повертає значення override-вказівника, якщо він не nil, інакше base.
func boolPtrOverride(base bool, override *bool) bool {
	if override != nil {
		return *override
	}
	return base
}
