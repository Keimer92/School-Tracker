//go:build android && cgo

// Implementación JNI real del puente. La versión para el resto de
// plataformas está en `bridge_other.go`.
package android

/*
#include <stdlib.h>
#include <string.h>

#include "jni_android.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"unsafe"

	d1 "github.com/Keimer92/Kit-Cloudflare-D1/go/syncengine"
	"schooltracker/internal/db"
	"schooltracker/internal/syncschema"
)

// Java_com_wails_app_SchoolTracker_nativeInit es el punto de entrada que
// Java invoca (`SchoolTracker.init(activity)` → `nativeInit()`).
//
// Su único trabajo es CAPTURAR el JavaVM: sin él no hay forma de obtener un
// JNIEnv desde un hilo de Go (los handlers de los comandos corren en goroutines
// que no son el hilo de Java).
//
//export Java_com_wails_app_SchoolTracker_nativeInit
func Java_com_wails_app_SchoolTracker_nativeInit(env *C.JNIEnv, obj C.jobject) {
	C.st_store_vm(env)
}

// Java_com_wails_app_SyncOnConnectWorker_nativeSyncD1 runs the shared D1 sync
// engine from WorkManager without starting the WebView.
//
// Return values: 0 = retryable failure, 1 = success without local changes,
// 2 = success with rows applied locally, 3 = D1 is no longer configured.
//
//export Java_com_wails_app_SyncOnConnectWorker_nativeSyncD1
func Java_com_wails_app_SyncOnConnectWorker_nativeSyncD1(env *C.JNIEnv, clazz C.jclass, filesDir C.jstring) C.jint {
	cPath := C.st_jstring_to_utf8(env, filesDir)
	if cPath == nil {
		return 0
	}
	dir := C.GoString(cPath)
	C.free(unsafe.Pointer(cPath))
	if dir == "" {
		return 0
	}

	conn, err := db.Open(filepath.Join(dir, db.FileName))
	if err != nil {
		log.Printf("[D1 background] open database: %v", err)
		return 0
	}
	defer conn.Close()

	cfg, err := d1.ReadConfig(conn)
	if err != nil {
		log.Printf("[D1 background] read config: %v", err)
		return 0
	}
	if cfg == nil || cfg.WorkerURL == "" || cfg.SchoolKey == "" {
		return 3
	}

	result, err := d1.SyncAll(syncschema.Must(), conn, d1.NewClient(cfg.WorkerURL, cfg.SchoolKey),
		d1.Options{Source: "android-workmanager"}, nil)
	if err != nil {
		log.Printf("[D1 background] sync failed: %v", err)
		return 0
	}

	changed := result.DeletedApplied > 0
	for _, count := range result.Pulled {
		changed = changed || count > 0
	}
	if changed {
		return 2
	}
	return 1
}

// callJava invoca `com.wails.app.SchoolTracker.call(method, json)` y devuelve
// el JSON crudo de la respuesta (sin parsear).
//
// Se encarga de:
//   - convertir los strings de Go a "modified UTF-8" (el formato que JNI
//     espera), porque Java no entiende el UTF-8 estándar para los caracteres
//     fuera del BMP (emojis) ni para el NUL;
//   - liberar las referencias locales de JNI y soltar el hilo si lo adjuntó.
func callJava(method, payload string) (string, error) {
	if method == "" {
		return "", errors.New("puente Android: falta el método")
	}

	cMethod := C.CString(string(toModifiedUTF8(method)))
	defer C.free(unsafe.Pointer(cMethod))

	cPayload := C.CString(string(toModifiedUTF8(payload)))
	defer C.free(unsafe.Pointer(cPayload))

	cResult := C.st_call_bridge(cMethod, cPayload)
	if cResult == nil {
		return "", fmt.Errorf(
			"no se pudo llamar a com.wails.app.SchoolTracker.call(%q): "+
				"la clase no está cargada o el método falló", method,
		)
	}
	defer C.free(unsafe.Pointer(cResult))

	// La respuesta viene en modified UTF-8: hay que convertirla a UTF-8 normal.
	return fromModifiedUTF8([]byte(C.GoString(cResult))), nil
}
