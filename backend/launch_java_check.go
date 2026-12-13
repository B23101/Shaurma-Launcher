package main

import (
	"fmt"

	"shaurma-launcher-backend/internal/java"
)

// java32BitMaxHeapMB — скільки пам'яті 32-бітна JVM надійно отримує (на Windows адресний простір дає ~1,5 ГБ).
const java32BitMaxHeapMB = 1536

// java32BitRAMWarning повертає попередження, якщо власна Java 32-бітна, а збірці виділено більше, ніж вона може взяти.
func java32BitRAMWarning(info *java.Info, maxRAMMB int) string {
	if info == nil || info.Bits != 32 || maxRAMMB <= java32BitMaxHeapMB {
		return ""
	}
	return fmt.Sprintf("Попередження: обрана Java 32-бітна і не може використати %d МБ пам'яті (межа близько %d МБ) — гра може не запуститись. Встановіть 64-бітну Java або використайте вбудовану Java лаунчера.", maxRAMMB, java32BitMaxHeapMB)
}
