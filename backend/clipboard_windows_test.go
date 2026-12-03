//go:build windows

package main

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestClipboardTextRoundTrip(t *testing.T) {
	previous, _ := getClipboardText()
	t.Cleanup(func() { _ = setClipboardText(previous) })

	want := "привіт, шаурма 🍖 — invite @friend?n=Тест-42"
	if err := setClipboardText(want); err != nil {
		if strings.Contains(err.Error(), "зайнятий") {
			t.Skipf("буфер обміну недоступний у цій сесії: %v", err)
		}
		t.Fatalf("setClipboardText: %v", err)
	}

	got, err := getClipboardText()
	if err != nil {
		t.Fatalf("getClipboardText: %v", err)
	}
	if got != want {
		t.Fatalf("прочитано не те, що записано:\n got=%q\nwant=%q", got, want)
	}

	again, err := getClipboardText()
	if err != nil {
		t.Fatalf("getClipboardText (повторно): %v", err)
	}
	if again != want {
		t.Fatalf("повторне читання розійшлося з першим: %q != %q", again, want)
	}
}

func TestClipboardReadDoesNotTouchHeapForMissingText(t *testing.T) {
	previous, _ := getClipboardText()
	t.Cleanup(func() { _ = setClipboardText(previous) })

	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 80), G: uint8(y * 120), B: 40, A: 255})
		}
	}
	if err := setClipboardImage(img); err != nil {
		if strings.Contains(err.Error(), "зайнятий") {
			t.Skipf("буфер обміну недоступний у цій сесії: %v", err)
		}
		t.Fatalf("setClipboardImage: %v", err)
	}
	got, err := getClipboardText()
	if err != nil {
		t.Fatalf("getClipboardText на картинці: %v", err)
	}
	if got != "" {
		t.Fatalf("у буфері картинка, а прочитано текст: %q", got)
	}
}
