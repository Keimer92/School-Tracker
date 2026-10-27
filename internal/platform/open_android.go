//go:build android

package platform

// OpenPath is a no-op on Android: there is no reliable "open folder" affordance
// on mobile, so exports there go through `guardar_en_descargas` instead.
func OpenPath(path string) error { return nil }
