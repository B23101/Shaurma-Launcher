//go:build !windows

package main

import (
	"os"
	"strconv"
	"strings"
)

// twinWindowControl — чи вміє система ховати й повертати вікна твінків.
const twinWindowControl = false

func setTwinWindow(int, bool) {}

func forgetTwinWindow(int) {}

// processStamp — час створення процесу в тактах від запуску системи; 0, якщо процесу немає.
func processStamp(pid int) int64 {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	// Назва процесу в дужках може містити пробіли, тому поля рахуються після неї.
	_, rest, ok := strings.Cut(string(data[strings.LastIndexByte(string(data), ')')+1:]), " ")
	fields := strings.Fields(rest)
	if !ok || len(fields) < 20 {
		return 0
	}
	n, _ := strconv.ParseInt(fields[19], 10, 64)
	return n
}
