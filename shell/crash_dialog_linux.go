//go:build linux

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>
#include <stdlib.h>

static void crash_dialog_closed(GObject *dialog, GAsyncResult *result, gpointer done) {
    gtk_alert_dialog_choose_finish(GTK_ALERT_DIALOG(dialog), result, NULL);
    *(gboolean *)done = TRUE;
}

// Процес завершується одразу після цього вікна, тому власного циклу подій достатньо.
static void show_crash_dialog(const char *message) {
    if (!gtk_init_check()) {
        return;
    }
    gboolean done = FALSE;
    GtkAlertDialog *dialog = gtk_alert_dialog_new("Shaurma Launcher");
    gtk_alert_dialog_set_detail(dialog, message);
    gtk_alert_dialog_choose(dialog, NULL, NULL, crash_dialog_closed, &done);
    while (!done) {
        g_main_context_iteration(NULL, TRUE);
    }
    g_object_unref(dialog);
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
