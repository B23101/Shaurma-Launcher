package main

import (
	"shaurma-launcher-backend/internal/sysinfo"
)

// osVersion повертає людську назву ОС для логів старту.
func osVersion() string {
	return sysinfo.Collect("").OS
}

// totalMemoryMiB повертає загальну фізичну оперативну пам'ять системи (МБ) або 0, якщо визначити не вдалось.
func totalMemoryMiB() int64 {
	return sysinfo.Collect("").TotalRAMMB
}

// autoGameRAM повертає рекомендовану RAM гри (МБ) під фізичну пам'ять системи.
func autoGameRAM(totalMB int64) int {
	if totalMB <= 0 {
		return 4096
	}
	switch {
	case totalMB <= 4096:
		return 2048
	case totalMB <= 6144:
		return 2560
	case totalMB <= 8192:
		return 3072
	case totalMB <= 12288:
		return 3584
	default:
		return 4096
	}
}
