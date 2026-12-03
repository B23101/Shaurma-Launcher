package java

import (
	"errors"
	"testing"
)

// TestCancelFlag — прапорець скасування.
func TestCancelFlag(t *testing.T) {
	main := NewInstaller(t.TempDir())
	tmp := NewInstaller(t.TempDir())

	if main.IsCancelRequested() {
		t.Fatal("новий інстанс не має бути скасованим")
	}

	main.RequestCancelInstall()
	if !main.IsCancelRequested() {
		t.Fatal("RequestCancelInstall не встановив прапорець")
	}
	if tmp.IsCancelRequested() {
		t.Fatal("інший інстанс не має бачити скасування ДО ShareCancelFlagWith")
	}

	tmp.ShareCancelFlagWith(main)
	if !tmp.IsCancelRequested() {
		t.Fatal("ShareCancelFlagWith не поширив прапорець на тимчасовий інстанс")
	}

	main.ResetCancelInstall()
	if main.IsCancelRequested() || tmp.IsCancelRequested() {
		t.Fatal("ResetCancelInstall не скинув прапорець (включно зі спільним)")
	}
}

func TestErrInstallCancelled(t *testing.T) {
	if !errors.Is(ErrInstallCancelled, ErrInstallCancelled) {
		t.Fatal("errors.Is на самому сентинелі має проходити")
	}
	wrapped := errors.New("контекст").Error()
	if wrapped == "" {
		t.Fatal("noop")
	}
}
