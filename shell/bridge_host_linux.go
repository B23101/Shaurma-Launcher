//go:build linux

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include "bridge.h"

// Прототипи //export-функцій з bridge_callbacks_linux.go — потрібні тут
// окремо, бо cgo компілює C-преамбулу КОЖНОГО файлу ізольовано: extern-
// декларації з преамбули bridge_callbacks_linux.go не видимі звідси,
// хоча символи (лінкер) ті самі. Без цього повторення initCallbacks()
// нижче не зміг би узяти адресу C.cgoEmit і т.д. — "could not determine
// what C.cgoXxx refers to". Сигнатури мають збігатись байт-в-байт з
// оригінальними extern-рядками в bridge_callbacks_linux.go — БЕЗ const
// (cgo генерує "char*", не "const char*", для *C.char-параметрів
// "//export"-функцій; перевірено реальною компіляцією GOOS=linux).
extern void cgoEmit(char* event, char* data_json);
extern void cgoWindowCreate(char* id, char* options_json);
extern void cgoWindowOp(char* id, char* op);
extern void cgoWindowSetSize(char* id, int w, int h);
extern void cgoWindowSetMinSize(char* id, int w, int h);
extern char* cgoWindowGetSize(char* id);
extern int cgoWindowIsVisible(char* id);
extern void cgoTraySet(char* icon_png_base64, char* tooltip, char* menu_json);
extern void cgoTrayDestroy(void);
extern char* cgoDialogOpenFile(char* options_json);
extern char* cgoDialogOpenFiles(char* options_json);
extern char* cgoDialogSaveFile(char* options_json);
extern void cgoBrowserOpenURL(char* url);
extern void cgoAppQuit(void);
extern void cgoFreeString(char* s);
extern void cgoPhaseComplete(void);
extern void cgoRunUpdater(void);

// Типізовані обгортки над dlsym-адресами — cgo не вміє викликати
// void* напряму як функцію, тому кожен символ приводимо до потрібного
// типу функції з bridge.h перед викликом.
static int call_backend_init(void *fn, const char *cfg, const BridgeCallbacks *cbs) {
    backend_init_fn f = (backend_init_fn)fn;
    return f(cfg, cbs);
}
static char* call_backend_invoke(void *fn, const char *method, const char *args) {
    backend_invoke_fn f = (backend_invoke_fn)fn;
    return f(method, args);
}
static void call_backend_shutdown(void *fn) {
    backend_shutdown_fn f = (backend_shutdown_fn)fn;
    f();
}
static void call_backend_free(void *fn, char *s) {
    backend_free_fn f = (backend_free_fn)fn;
    f(s);
}

// Адреса C-пам'яті, що зберігалась у Go як число, перетворюється на вказівник тут.
static void free_address(uintptr_t p) {
    free((void *)p);
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// dllModule — завантажений .so-модуль з адресами чотирьох функцій контракту.
type dllModule struct {
	handle   unsafe.Pointer
	init     unsafe.Pointer
	invoke   unsafe.Pointer
	shutdown unsafe.Pointer
	free     unsafe.Pointer
}

// loadModule відкриває backend.so/updater.so (dlopen) і резолвить чотири обов'язкові символи (dlsym).
func loadModule(path string) (*dllModule, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	const rtldNow = 2
	h := C.dlopen(cPath, rtldNow)
	if h == nil {
		return nil, fmt.Errorf("dlopen(%s): %s", path, C.GoString(C.dlerror()))
	}

	m := &dllModule{handle: h}
	syms := map[string]*unsafe.Pointer{
		"backend_init":     &m.init,
		"backend_invoke":   &m.invoke,
		"backend_shutdown": &m.shutdown,
		"backend_free":     &m.free,
	}
	for name, dst := range syms {
		cName := C.CString(name)
		p := C.dlsym(h, cName)
		C.free(unsafe.Pointer(cName))
		if p == nil {
			C.dlclose(h)
			return nil, fmt.Errorf("dlsym(%s): %s", name, C.GoString(C.dlerror()))
		}
		*dst = p
	}
	return m, nil
}

// initModule кличе backend_init(configJSON, &callbacks).
func (m *dllModule) initModule(configJSON string, cbs *bridgeCallbacksC) int {
	cCfg := C.CString(configJSON)
	defer C.free(unsafe.Pointer(cCfg))
	r := C.call_backend_init(m.init, cCfg, (*C.BridgeCallbacks)(bridgeCBNative))
	return int(r)
}

// invokeModule кличе backend_invoke.
func (m *dllModule) invokeModule(method, argsJSON string) string {
	if m == nil || m.invoke == nil {
		return `{"ok":false,"error":"модуль не завантажено"}`
	}
	cMethod := C.CString(method)
	cArgs := C.CString(argsJSON)
	defer C.free(unsafe.Pointer(cMethod))
	defer C.free(unsafe.Pointer(cArgs))

	r := C.call_backend_invoke(m.invoke, cMethod, cArgs)
	if r == nil {
		return `{"ok":false,"error":"backend_invoke повернув NULL"}`
	}
	s := C.GoString(r)
	if m.free != nil {
		C.call_backend_free(m.free, r)
	}
	return s
}

// shutdownModule кличе backend_shutdown перед вивантаженням .so.
func (m *dllModule) shutdownModule() {
	if m != nil && m.shutdown != nil {
		C.call_backend_shutdown(m.shutdown)
	}
}

// allocCString виділяє C-пам'ять (malloc) під NUL-завершений рядок для значень.
func allocCString(s string) uintptr {
	p := C.CString(s)
	return uintptr(unsafe.Pointer(p))
}

// freeCString звільняє пам'ять, виділену allocCString (free).
func freeCString(p uintptr) {
	if p != 0 {
		C.free_address(C.uintptr_t(p))
	}
}

// На Linux структура заповнюється реальними адресами C-функцій.
type bridgeCallbacksC struct {
	structVersion    uint32
	_pad             uint32
	emit             unsafe.Pointer
	windowCreate     unsafe.Pointer
	windowOp         unsafe.Pointer
	windowSetSize    unsafe.Pointer
	windowGetSize    unsafe.Pointer
	windowIsVisible  unsafe.Pointer
	traySet          unsafe.Pointer
	trayDestroy      unsafe.Pointer
	dialogOpenFile   unsafe.Pointer
	browserOpenURL   unsafe.Pointer
	appQuit          unsafe.Pointer
	freeString       unsafe.Pointer
	dialogOpenFiles  unsafe.Pointer
	dialogSaveFile   unsafe.Pointer
	windowSetMinSize unsafe.Pointer
	phaseComplete    unsafe.Pointer
	runUpdater       unsafe.Pointer
}

// bridgeCB лишається лише для сумісності сигнатур з bridge_service.go / updater_phase.go.
var bridgeCB bridgeCallbacksC

// bridgeCBNative — вказівник на BridgeCallbacks, виділену в C-купі (malloc), а не в Go-пам'яті.
var bridgeCBNative unsafe.Pointer

// initCallbacks виділяє C-пам'ять під BridgeCallbacks і заповнює її адресами C-обгорток над //export Go-функціями.
func initCallbacks() {
	p := C.malloc(C.size_t(unsafe.Sizeof(C.BridgeCallbacks{})))
	cb := (*C.BridgeCallbacks)(p)

	cb.struct_version = 2
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.emit)) = unsafe.Pointer(C.cgoEmit)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.window_create)) = unsafe.Pointer(C.cgoWindowCreate)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.window_op)) = unsafe.Pointer(C.cgoWindowOp)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.window_set_size)) = unsafe.Pointer(C.cgoWindowSetSize)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.window_get_size)) = unsafe.Pointer(C.cgoWindowGetSize)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.window_is_visible)) = unsafe.Pointer(C.cgoWindowIsVisible)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.tray_set)) = unsafe.Pointer(C.cgoTraySet)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.tray_destroy)) = unsafe.Pointer(C.cgoTrayDestroy)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.dialog_open_file)) = unsafe.Pointer(C.cgoDialogOpenFile)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.browser_open_url)) = unsafe.Pointer(C.cgoBrowserOpenURL)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.app_quit)) = unsafe.Pointer(C.cgoAppQuit)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.free_string)) = unsafe.Pointer(C.cgoFreeString)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.dialog_open_files)) = unsafe.Pointer(C.cgoDialogOpenFiles)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.dialog_save_file)) = unsafe.Pointer(C.cgoDialogSaveFile)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.window_set_min_size)) = unsafe.Pointer(C.cgoWindowSetMinSize)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.phase_complete)) = unsafe.Pointer(C.cgoPhaseComplete)
	*(*unsafe.Pointer)(unsafe.Pointer(&cb.run_updater)) = unsafe.Pointer(C.cgoRunUpdater)

	bridgeCBNative = p
}
