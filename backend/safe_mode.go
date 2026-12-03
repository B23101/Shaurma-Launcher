package main

import "os"

// safeModeEnv — те саме ім'я змінної.
const safeModeEnv = "SHAURMA_SAFE_MODE"

// safeModeActive — чи процес запущено у безпечному режимі.
func safeModeActive() bool {
	switch os.Getenv(safeModeEnv) {
	case "", "0", "false":
		return false
	}
	return true
}
