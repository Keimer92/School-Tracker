// Cabecera del puente JNI de School Tracker.
//
// Las definiciones viven en `jni_android.c` (archivo aparte) porque el
// `//export` de cgo exige que el preámbulo del archivo Go contenga SOLO
// declaraciones: si los helpers estuvieran definidos en el preámbulo, se
// duplicarían en el C generado por cgo y el enlazado fallaría.
#ifndef SCHOOLTRACKER_JNI_ANDROID_H
#define SCHOOLTRACKER_JNI_ANDROID_H

#include <jni.h>

// st_store_vm guarda el JavaVM en una variable global (la captura el
// `nativeInit` que llama Java).
void st_store_vm(JNIEnv *env);

// st_call_bridge invoca el método estático
// `com.wails.app.SchoolTracker.call(String, String)` y devuelve una copia
// (malloc) de la respuesta, o NULL si falló. El llamador la libera con free().
char *st_call_bridge(const char *method, const char *json);

// st_jstring_to_utf8 returns a malloc-owned copy of a Java string in modified
// UTF-8. The caller must free it.
char *st_jstring_to_utf8(JNIEnv *env, jstring value);

#endif // SCHOOLTRACKER_JNI_ANDROID_H
