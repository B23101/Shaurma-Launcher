package servers

import "testing"

// Рядок встановлення потрапляє в консоль один раз.
func TestNotifyInstallLineStoredOnce(t *testing.T) {
	m := NewManager()
	m.NotifyInstallLine("srv-1", "[SYSTEM] Сервер: stopped (PID: 38020)")

	snap := m.GetServerConsoleSnapshot("srv-1")
	if len(snap) != 1 {
		t.Fatalf("очікували 1 рядок у буфері консолі, отримали %d: %+v", len(snap), snap)
	}
	if snap[0].Text != "[SYSTEM] Сервер: stopped (PID: 38020)" {
		t.Fatalf("текст рядка зіпсовано: %q", snap[0].Text)
	}
}
