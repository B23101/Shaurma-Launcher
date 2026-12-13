//go:build linux && cgo && !android

package main

/*
#cgo pkg-config: gio-2.0
#include <stdlib.h>
#include <gio/gio.h>

static int shaurmaSetApplicationID(const char *id) {
	GApplication *app = g_application_get_default();
	if (app == NULL || g_application_get_is_registered(app) || !g_application_id_is_valid(id)) {
		return 0;
	}
	g_application_set_application_id(app, id);
	return 1;
}
*/
import "C"

import (
	"os"
	"unsafe"
)

// applyFlatpakAppID — у Flatpak робить GTK application-id рівним app-id пакета.
// Wails ставить «org.wails.<назва>», а WebKitGTK будує з нього D-Bus-ім'я
// веб-процесу (<id>.Sandboxed.WebProcess-…). Портал Flatpak приймає лише імена
// під app-id пакета, інакше веб-процес не стартує і лаунчер падає з SIGABRT.
// Викликати після application.New і до app.Run (доки застосунок не зареєстровано).
func applyFlatpakAppID() {
	id := os.Getenv("FLATPAK_ID")
	if id == "" {
		return
	}
	cID := C.CString(id)
	defer C.free(unsafe.Pointer(cID))
	if C.shaurmaSetApplicationID(cID) == 0 {
		bootstrapLog(exeDir(), "shell: не вдалося встановити application-id "+id)
	}
}
