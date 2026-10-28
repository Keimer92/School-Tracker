//go:build !android || !cgo

// Versión "de escritorio" del puente: el JNI no existe fuera de Android (ni
// tampoco en builds Android sin cgo, como el de `wails3 generate bindings`),
// así que las funciones devuelven un error explícito y el código de negocio
// compila igual en todas las plataformas.
package android

// callJava siempre falla fuera de Android.
func callJava(method, payload string) (string, error) {
	return "", ErrNoAndroid
}

// Background sync configuration treats ErrNoAndroid as a desktop no-op in
// the shared command wrappers.
