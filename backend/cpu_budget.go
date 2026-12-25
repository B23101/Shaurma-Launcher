package main

import (
	"os"
	"runtime"
)

// leaveCoresForUI лишає чверть ядер вікну лаунчера та грі: розпаковка, хеші й перевірки збірок не займають
// увесь процесор. Значення GOMAXPROCS, яке задав користувач, важливіше.
func leaveCoresForUI() {
	if os.Getenv("GOMAXPROCS") == "" {
		runtime.GOMAXPROCS(max(2, runtime.NumCPU()*3/4))
	}
}
