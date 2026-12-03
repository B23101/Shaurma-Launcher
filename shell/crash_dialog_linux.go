//go:build linux

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>
#include <stdlib.h>

static void show_crash_dialog(const char* message) {
    if (!gtk_is_initialized()) {
        gtk_init();
    }
    GtkWidget *dialog = gtk_message_dialog_new(
        NULL,
        GTK_DIALOG_MODAL,
        GTK_MESSAGE_ERROR,
        GTK_BUTTONS_OK,
        "%s",
        message
    );
    gtk_window_set_title(GTK_WINDOW(dialog), "Shaurm Launcher — error");
    // GTK4 gtk_dialog_run був видалений в бік async — але для
    // one-shot стартового crash-діалогу (процес одразу завершується
    // після закриття) простіше й надійніше просто показати вікно і
    // прокрутити main loop, поки воно не закриється, ніж підписуватись
    // на "response" сигнал і городити callback-інфраструктуру заради
    // одного повідомлення, яке бачить хіба що розробник.
    g_signal_connect_swapped(dialog, "response", G_CALLBACK(gtk_window_destroy), dialog);
    gtk_window_present(GTK_WINDOW(dialog));
    while (GTK_IS_WIDGET(dialog) && gtk_widget_get_visible(dialog)) {
        g_main_context_iteration(NULL, TRUE);
    }
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func showStartupCrashDialog(stack string) {
	msg := fmt.Sprintf("Shaurm Launcher crashed during startup:\n\n%s\n\nCheck logs: ~/.shaurm/logs", stack)
	cmsg := C.CString(msg)
	defer C.free(unsafe.Pointer(cmsg))
	C.show_crash_dialog(cmsg)
}
