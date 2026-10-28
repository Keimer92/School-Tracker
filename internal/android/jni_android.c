//go:build android && cgo

// Puente JNI de School Tracker (capa C).
//
// El patrón es el mismo que usa el módulo de Wails
// (`pkg/application/application_android.go`): una variable global con el
// JavaVM, un helper que obtiene el JNIEnv del hilo actual (adjuntándolo si
// hace falta) y helpers que llaman métodos de Java liberando SIEMPRE las
// referencias locales.

#include <jni.h>
#include <stdlib.h>
#include <string.h>

#include "jni_android.h"

// JavaVM global (lo captura `nativeInit`).
static JavaVM *g_st_vm = NULL;

// Nombre de la clase Java y firma del método estático `call`.
#define ST_CLASS_NAME "com/wails/app/SchoolTracker"
#define ST_CALL_SIG "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;"

void st_store_vm(JNIEnv *env) {
    if (env == NULL) {
        return;
    }
    if ((*env)->GetJavaVM(env, &g_st_vm) != 0) {
        g_st_vm = NULL;
    }
}

// Devuelve el JNIEnv del hilo actual. Si el hilo no es de Java, lo adjunta y
// marca en *needs_detach que hay que soltarlo después.
static JNIEnv *st_get_env(int *needs_detach) {
    *needs_detach = 0;
    if (g_st_vm == NULL) {
        return NULL;
    }
    JNIEnv *env = NULL;
    jint r = (*g_st_vm)->GetEnv(g_st_vm, (void **)&env, JNI_VERSION_1_6);
    if (r == JNI_EDETACHED) {
        if ((*g_st_vm)->AttachCurrentThread(g_st_vm, &env, NULL) != 0) {
            return NULL;
        }
        *needs_detach = 1;
    } else if (r != JNI_OK) {
        return NULL;
    }
    return env;
}

// Suelta el hilo si `st_get_env` lo adjuntó.
static void st_release_env(int needs_detach) {
    if (needs_detach && g_st_vm != NULL) {
        (*g_st_vm)->DetachCurrentThread(g_st_vm);
    }
}

// Limpia la excepción pendiente de Java (si la hay) para no envenenar la
// siguiente llamada JNI.
static void st_clear_exception(JNIEnv *env) {
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionDescribe(env);
        (*env)->ExceptionClear(env);
    }
}

char *st_call_bridge(const char *method, const char *json) {
    if (g_st_vm == NULL || method == NULL || json == NULL) {
        return NULL;
    }

    int detach = 0;
    JNIEnv *env = st_get_env(&detach);
    if (env == NULL) {
        return NULL;
    }

    char *result = NULL;

    jclass cls = (*env)->FindClass(env, ST_CLASS_NAME);
    if (cls == NULL) {
        st_clear_exception(env);
        st_release_env(detach);
        return NULL;
    }

    jmethodID mid = (*env)->GetStaticMethodID(env, cls, "call", ST_CALL_SIG);
    if (mid == NULL) {
        st_clear_exception(env);
        (*env)->DeleteLocalRef(env, cls);
        st_release_env(detach);
        return NULL;
    }

    jstring jmethod = (*env)->NewStringUTF(env, method);
    jstring jjson = (*env)->NewStringUTF(env, json);
    if (jmethod == NULL || jjson == NULL) {
        st_clear_exception(env);
        if (jmethod != NULL) {
            (*env)->DeleteLocalRef(env, jmethod);
        }
        if (jjson != NULL) {
            (*env)->DeleteLocalRef(env, jjson);
        }
        (*env)->DeleteLocalRef(env, cls);
        st_release_env(detach);
        return NULL;
    }

    jstring jresult = (jstring)(*env)->CallStaticObjectMethod(env, cls, mid, jmethod, jjson);
    st_clear_exception(env);

    if (jresult != NULL) {
        const char *chars = (*env)->GetStringUTFChars(env, jresult, NULL);
        if (chars != NULL) {
            result = strdup(chars);
            (*env)->ReleaseStringUTFChars(env, jresult, chars);
        }
        (*env)->DeleteLocalRef(env, jresult);
    }

    // Referencias locales: hay que liberarlas o el hilo acumula basura y
    // Android aborta con "JNI local refs overflow".
    (*env)->DeleteLocalRef(env, jmethod);
    (*env)->DeleteLocalRef(env, jjson);
    (*env)->DeleteLocalRef(env, cls);

    st_release_env(detach);
    return result;
}

char *st_jstring_to_utf8(JNIEnv *env, jstring value) {
    if (env == NULL || value == NULL) {
        return NULL;
    }

    const char *chars = (*env)->GetStringUTFChars(env, value, NULL);
    if (chars == NULL) {
        st_clear_exception(env);
        return NULL;
    }

    char *copy = strdup(chars);
    (*env)->ReleaseStringUTFChars(env, value, chars);
    return copy;
}
