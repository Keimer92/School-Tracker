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
	"unsafe"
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
