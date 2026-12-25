//go:build linux && cgo && !android && !server

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

// Wails під GTK4 не робить вікно прозорим сам (setTransparent там порожній):
// фон GtkWindow малює тема, тому кути лишаються квадратними. Знімаємо його з
// усіх безрамкових вікон (Wails вішає на них клас wails-frameless).
static void shaurma_clear_frameless_background(void) {
    if (!gtk_init_check()) return;
    GdkDisplay* display = gdk_display_get_default();
    if (display == NULL) return;
    GtkCssProvider* provider = gtk_css_provider_new();
    gtk_css_provider_load_from_string(provider,
        "window.wails-frameless { background: transparent; box-shadow: none; }");
    gtk_style_context_add_provider_for_display(display, GTK_STYLE_PROVIDER(provider),
        GTK_STYLE_PROVIDER_PRIORITY_APPLICATION + 1);
    g_object_unref(provider);
}
*/
import "C"

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var roundedCornersOnce sync.Once

// prepareRoundedCorners — один раз дозволяє безрамковим вікнам мати прозорі кути.
// Сам радіус задає сторінка (frontend/src/lib/ui/windowCorners.ts).
func prepareRoundedCorners() {
	roundedCornersOnce.Do(func() {
		application.InvokeAsync(func() { C.shaurma_clear_frameless_background() })
	})
}
