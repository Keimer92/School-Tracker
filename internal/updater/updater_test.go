package updater

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

// TestParseManifiestoFormaPropia: el manifiesto de School Tracker.
func TestParseManifiestoFormaPropia(t *testing.T) {
	cuerpo := []byte(`{
		"version": "1.2.0",
		"name": "School Tracker 1.2.0",
		"notes": "Arreglos varios",
		"publishedAt": "2026-10-20T12:00:00Z",
		"url": "https://example.org/releases/v1.2.0",
		"artifacts": [
			{"url": "https://example.org/school-tracker.exe", "filename": "school-tracker.exe",
			 "platform": "windows", "arch": "amd64", "size": 42}
		]
	}`)

	man, err := parseManifiesto(cuerpo)
	if err != nil {
		t.Fatalf("parseManifiesto: %v", err)
	}
	if man.Version != "1.2.0" {
		t.Errorf("versión: se esperaba 1.2.0, se obtuvo %q", man.Version)
	}
	if man.Notes != "Arreglos varios" {
		t.Errorf("notas: se esperaba %q, se obtuvo %q", "Arreglos varios", man.Notes)
	}
	if man.URL != "https://example.org/releases/v1.2.0" {
		t.Errorf("url pública: se esperaba %q, se obtuvo %q", "https://example.org/releases/v1.2.0", man.URL)
	}
	if len(man.Artifacts) != 1 || man.Artifacts[0].Size != 42 {
		t.Fatalf("artefactos: se esperaba 1 artefacto de 42 bytes, se obtuvo %+v", man.Artifacts)
	}
}

// TestParseManifiestoFormaGitHub: el JSON de la API de releases de GitHub.
func TestParseManifiestoFormaGitHub(t *testing.T) {
	cuerpo := []byte(`{
		"tag_name": "v2.0.0",
		"name": "Escuela 2.0.0",
		"body": "Notas de la release",
		"html_url": "https://github.com/keimer/school-tracker/releases/tag/v2.0.0",
		"published_at": "2026-10-01T10:00:00Z",
		"assets": [
			{"name": "school-tracker-x64.exe", "browser_download_url": "https://example.org/a.exe", "size": 7},
			{"name": "school-tracker-universal.apk", "browser_download_url": "https://example.org/a.apk", "size": 9}
		]
	}`)

	man, err := parseManifiesto(cuerpo)
	if err != nil {
		t.Fatalf("parseManifiesto: %v", err)
	}
	if man.Version != "v2.0.0" {
		t.Errorf("versión: se esperaba v2.0.0, se obtuvo %q", man.Version)
	}
	if man.Notes != "Notas de la release" {
		t.Errorf("notas: se esperaba %q, se obtuvo %q", "Notas de la release", man.Notes)
	}
	if man.URL != "https://github.com/keimer/school-tracker/releases/tag/v2.0.0" {
		t.Errorf("url pública: se obtuvo %q", man.URL)
	}
	if len(man.Artifacts) != 2 {
		t.Fatalf("artefactos: se esperaban 2, se obtuvieron %d", len(man.Artifacts))
	}
	if man.Artifacts[0].URL != "https://example.org/a.exe" {
		t.Errorf("url del artefacto: se obtuvo %q", man.Artifacts[0].URL)
	}
}

// TestParseManifiestoSinVersion: un manifiesto sin versión es un error claro.
func TestParseManifiestoSinVersion(t *testing.T) {
	if _, err := parseManifiesto([]byte(`{"name": "algo"}`)); err == nil {
		t.Fatal("se esperaba error con un manifiesto sin versión")
	}
}

// TestElegirArtifactoWindows: en Windows se elige el `.exe` de 64 bits.
func TestElegirArtifactoWindows(t *testing.T) {
	arts := []artefacto{
		{URL: "https://x/a.apk", Filename: "school-tracker.apk"},
		{URL: "https://x/a32.exe", Filename: "school-tracker-x86.exe"},
		{URL: "https://x/a64.exe", Filename: "school-tracker-x64.exe"},
	}
	art, ok := elegirArtifacto(arts, "windows", "amd64")
	if !ok {
		t.Fatal("no se encontró artefacto para windows/amd64")
	}
	if art.Filename != "school-tracker-x64.exe" {
		t.Errorf("se esperaba school-tracker-x64.exe, se obtuvo %q", art.Filename)
	}
}

// TestElegirArtifactoAndroid: en Android se elige el `.apk`.
func TestElegirArtifactoAndroid(t *testing.T) {
	arts := []artefacto{
		{URL: "https://x/a.exe", Filename: "school-tracker.exe"},
		{URL: "https://x/a.apk", Filename: "school-tracker-universal.apk"},
	}
	art, ok := elegirArtifacto(arts, "android", "arm64")
	if !ok {
		t.Fatal("no se encontró artefacto para android/arm64")
	}
	if art.Filename != "school-tracker-universal.apk" {
		t.Errorf("se esperaba el .apk, se obtuvo %q", art.Filename)
	}
}

// TestElegirArtifactoSinCoincidencia: si no hay nada para la plataforma, no hay artefacto.
func TestElegirArtifactoSinCoincidencia(t *testing.T) {
	arts := []artefacto{{URL: "https://x/a.apk", Filename: "school-tracker.apk"}}
	if _, ok := elegirArtifacto(arts, "windows", "amd64"); ok {
		t.Fatal("no debería haber artefacto para windows")
	}
}

// TestEsMasNueva: comparación de versiones por partes.
func TestEsMasNueva(t *testing.T) {
	casos := []struct {
		a, b string
		ok   bool
	}{
		{"1.2.0", "1.1.9", true},
		{"1.2.0", "1.2.0", false},
		{"1.2.0", "1.2.1", false},
		{"2.0.0", "1.99.99", true},
		{"1.2", "1.2.0", false},
		{"", "1.0.0", false},
	}
	for _, c := range casos {
		if got := esMasNueva(c.a, c.b); got != c.ok {
			t.Errorf("esMasNueva(%q, %q) = %v, se esperaba %v", c.a, c.b, got, c.ok)
		}
	}
}

// TestProviderCheckSinManifiesto: un 404 significa "no hay nada published".
func TestProviderCheckSinManifiesto(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	p, err := NewProvider(srv.URL)
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	rel, err := p.Check(context.Background(), wailsupdater.CheckRequest{
		CurrentVersion: "1.0.0", Platform: "windows", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if rel != nil {
		t.Errorf("se esperaba nil (sin actualización), se obtuvo %+v", rel)
	}
}

// TestProviderCheckYDescarga: el ciclo completo contra un manifiesto de prueba.
func TestProviderCheckYDescarga(t *testing.T) {
	contenido := []byte("contenido del binario")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifiesto.json":
			man := map[string]any{
				"version": "2.0.0",
				"name":    "School Tracker 2.0.0",
				"notes":   "Novedades",
				"url":     "https://example.org/v2.0.0",
				"artifacts": []map[string]any{{
					"url":      srv.URL + "/school-tracker.exe",
					"filename": "school-tracker.exe",
					"platform": "windows",
					"arch":     "amd64",
					"size":     len(contenido),
				}},
			}
			_ = json.NewEncoder(w).Encode(man)
		default:
			_, _ = w.Write(contenido)
		}
	}))
	defer srv.Close()

	p, err := NewProvider(srv.URL + "/manifiesto.json")
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}

	rel, err := p.Check(context.Background(), wailsupdater.CheckRequest{
		CurrentVersion: "1.0.0", Platform: "windows", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if rel == nil {
		t.Fatal("se esperaba una release")
	}
	if rel.Version != "2.0.0" {
		t.Errorf("versión: se esperaba 2.0.0, se obtuvo %q", rel.Version)
	}
	if rel.Notes != "Novedades" {
		t.Errorf("notas: se obtuvo %q", rel.Notes)
	}
	if rel.Metadata[claveURLArtifacto] != srv.URL+"/school-tracker.exe" {
		t.Errorf("url del artefacto: se obtuvo %v", rel.Metadata[claveURLArtifacto])
	}

	var destino []byte
	var ultimo, total int64
	err = p.Download(context.Background(), rel, &escritor{buf: &destino}, func(written, tot int64) {
		ultimo, total = written, tot
	})
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if string(destino) != string(contenido) {
		t.Errorf("contenido descargado: %q", destino)
	}
	if ultimo != int64(len(contenido)) || total != int64(len(contenido)) {
		t.Errorf("progreso: escrito=%d total=%d", ultimo, total)
	}
}

// TestProviderCheckVersionVieja: si la release es más vieja, no hay actualización.
func TestProviderCheckVersionVieja(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":"0.9.0","artifacts":[{"url":"https://x/a.exe","filename":"a.exe"}]}`))
	}))
	defer srv.Close()

	p, _ := NewProvider(srv.URL)
	rel, err := p.Check(context.Background(), wailsupdater.CheckRequest{
		CurrentVersion: "1.0.0", Platform: "windows", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if rel != nil {
		t.Errorf("se esperaba nil (ya está al día), se obtuvo %+v", rel)
	}
}

// TestComprobarEnAndroidPlayStore: si la app vino de Google Play, no se ofrece
// auto-actualización (la política lo prohíbe).
func TestComprobarEnAndroidPlayStore(t *testing.T) {
	plataformaAndroid = true
	defer func() { plataformaAndroid = false }()

	anterior := origenInstaladorAndroid
	origenInstaladorAndroid = func() (string, error) { return "play", nil }
	defer func() { origenInstaladorAndroid = anterior }()

	if _, err := defaultService.Comprobar(context.Background()); err == nil {
		t.Fatal("se esperaba un error en Android con Play")
	} else if err != ErrAndroidPlayStore {
		t.Errorf("se esperaba ErrAndroidPlayStore, se obtuvo %v", err)
	}
}

// TestComprobarEnAndroidSideload: un APK instalado a mano sí recibe la oferta
// de actualización, y se elige el artefacto android.
func TestComprobarEnAndroidSideload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"version": "9.9.9",
			"artifacts": [
				{"url": "https://example.org/school-tracker.exe", "filename": "school-tracker.exe",
				 "platform": "windows", "arch": "amd64", "size": 10},
				{"url": "https://example.org/school-tracker.apk", "filename": "school-tracker.apk",
				 "platform": "android", "arch": "arm64", "size": 20}
			]
		}`))
	}))
	defer srv.Close()

	plataformaAndroid = true
	defer func() { plataformaAndroid = false }()

	anteriorOrigen := origenInstaladorAndroid
	origenInstaladorAndroid = func() (string, error) { return "sideload", nil }
	defer func() { origenInstaladorAndroid = anteriorOrigen }()

	prov, err := NewProvider(srv.URL)
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	anteriorProv, anteriorVersion := defaultService.prov, defaultService.version
	defaultService.prov = prov
	defaultService.version = "1.0.0"
	defer func() {
		defaultService.prov = anteriorProv
		defaultService.version = anteriorVersion
	}()

	estado, err := defaultService.Comprobar(context.Background())
	if err != nil {
		t.Fatalf("Comprobar: %v", err)
	}
	if !estado.Disponible || estado.Version != "9.9.9" {
		t.Fatalf("estado inesperado: %+v", estado)
	}
	if estado.Soporte != "propia" || estado.Plataforma != "android" {
		t.Fatalf("soporte/plataforma: %q/%q", estado.Soporte, estado.Plataforma)
	}
	if estado.Asset == nil || estado.Asset.Nombre != "school-tracker.apk" {
		t.Fatalf("se esperaba el artefacto android, se obtuvo %+v", estado.Asset)
	}
}

// TestDescargarAPKVerificaSHA: el APK se escribe solo si el sha256 coincide, y
// un digest distinto no deja ni el archivo final ni el parcial.
func TestDescargarAPKVerificaSHA(t *testing.T) {
	contenido := []byte("APK de prueba")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(contenido)
	}))
	defer srv.Close()

	prov, err := NewProvider(srv.URL)
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	suma := sha256.Sum256(contenido)

	rel := &wailsupdater.Release{
		Version:  "2.0.0",
		Artifact: wailsupdater.Artifact{Filename: "school-tracker.apk", Size: int64(len(contenido))},
		Metadata: map[string]any{claveURLArtifacto: srv.URL + "/school-tracker.apk"},
		Verification: &wailsupdater.Verification{
			DigestAlgo: "sha256",
			Digest:     suma[:],
		},
	}

	dir := t.TempDir()
	destino := filepath.Join(dir, "school-tracker.apk")
	if err := descargarAPK(context.Background(), prov, rel, destino, nil); err != nil {
		t.Fatalf("descargarAPK: %v", err)
	}
	datos, err := os.ReadFile(destino)
	if err != nil {
		t.Fatalf("leyendo el APK: %v", err)
	}
	if string(datos) != string(contenido) {
		t.Fatalf("contenido inesperado: %q", datos)
	}

	// Digest incorrecto: no queda nada en disco. Se usa otra ruta para no
	// confundir el archivo bueno de la descarga anterior.
	rel.Verification.Digest = []byte("otro digest")
	destinoMalo := filepath.Join(dir, "malo.apk")
	if err := descargarAPK(context.Background(), prov, rel, destinoMalo, nil); err == nil {
		t.Fatal("se esperaba un error de verificación")
	}
	if _, err := os.Stat(destinoMalo); !os.IsNotExist(err) {
		t.Fatalf("el APK inválido no se borró: %v", err)
	}
	if _, err := os.Stat(destinoMalo + ".part"); !os.IsNotExist(err) {
		t.Fatalf("el .part no se borró: %v", err)
	}
}

// TestApkCacheValido: un APK ya descargado se reutiliza si coincide el tamaño
// y el sha256 del manifiesto, y se descarta si cualquiera de los dos cambió.
func TestApkCacheValido(t *testing.T) {
	contenido := []byte("APK de prueba cacheado")
	suma := sha256.Sum256(contenido)
	dir := t.TempDir()
	destino := filepath.Join(dir, "school-tracker.apk")
	if err := os.WriteFile(destino, contenido, 0o644); err != nil {
		t.Fatal(err)
	}
	rel := &wailsupdater.Release{
		Version:      "2.0.0",
		Artifact:     wailsupdater.Artifact{Filename: "school-tracker.apk", Size: int64(len(contenido))},
		Verification: &wailsupdater.Verification{DigestAlgo: "sha256", Digest: suma[:]},
	}
	if ok, tam := apkCacheValido(destino, rel); !ok || tam != int64(len(contenido)) {
		t.Fatalf("deberia reutilizar el APK cacheado: ok=%v tam=%d", ok, tam)
	}
	rel.Verification.Digest = []byte("otro digest")
	if ok, _ := apkCacheValido(destino, rel); ok {
		t.Fatal("no deberia aceptar un digest distinto")
	}
	rel.Verification.Digest = suma[:]
	rel.Artifact.Size = int64(len(contenido)) + 1
	if ok, _ := apkCacheValido(destino, rel); ok {
		t.Fatal("no deberia aceptar un tamaño distinto")
	}
}

// escritor es un io.Writer de pruebas.
type escritor struct {
	buf *[]byte
}

func (e *escritor) Write(p []byte) (int, error) {
	*e.buf = append(*e.buf, p...)
	return len(p), nil
}

// TestServiceComprobar: el comando `updater_check` de punta a punta contra un
// manifiesto de prueba (usando la variable de entorno para no tocar la URL
// compilada).
func TestServiceComprobar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"version": "9.9.9",
			"name": "School Tracker 9.9.9",
			"notes": "Notas de prueba",
			"url": "https://example.org/v9.9.9",
			"artifacts": [
				{"url": "https://example.org/school-tracker.exe", "filename": "school-tracker.exe",
				 "platform": "windows", "arch": "amd64", "size": 123}
			]
		}`))
	}))
	defer srv.Close()

	t.Setenv(envReleaseURL, srv.URL)

	app := application.New(application.Options{Name: "school-tracker-test"})
	if err := Configure(app, "1.0.0"); err != nil {
		if errors.Is(err, wailsupdater.ErrAlreadyConfigured) {
			// El actualizador es un singleton por proceso: si el test se
			// repite (-count=2) no se puede reconfigurar.
			t.Skip("el actualizador ya estaba configurado en este proceso")
		}
		t.Fatalf("Configure: %v", err)
	}

	estado, err := defaultService.Comprobar(context.Background())
	if err != nil {
		t.Fatalf("Comprobar: %v", err)
	}
	if !estado.Disponible {
		t.Fatal("se esperaba una actualización disponible")
	}
	if estado.Version != "9.9.9" {
		t.Errorf("versión: se esperaba 9.9.9, se obtuvo %q", estado.Version)
	}
	if estado.Notas != "Notas de prueba" {
		t.Errorf("notas: se obtuvo %q", estado.Notas)
	}
	if estado.Asset == nil || estado.Asset.Nombre != "school-tracker.exe" {
		t.Errorf("asset: se obtuvo %+v", estado.Asset)
	}
	if estado.Asset != nil && estado.Asset.Tam != 123 {
		t.Errorf("tamaño del asset: se obtuvo %d", estado.Asset.Tam)
	}
	if estado.URLPublica != "https://example.org/v9.9.9" {
		t.Errorf("url pública: se obtuvo %q", estado.URLPublica)
	}
}

// TestProgresoDeEvento: el `pkg/updater` emite `Progress` POR VALOR. Cuando el
// handler solo aceptaba `*Progress`, la aserción fallaba en silencio y la barra
// de progreso se quedaba clavada en 0 % aunque la actualización funcionara.
func TestProgresoDeEvento(t *testing.T) {
	valor := wailsupdater.Progress{Written: 512, Total: 1024, Rate: 2048}

	if p, ok := progresoDeEvento(&application.CustomEvent{Data: valor}); !ok || p.Written != 512 {
		t.Fatalf("payload por valor: ok=%v p=%+v", ok, p)
	}
	if p, ok := progresoDeEvento(&application.CustomEvent{Data: &valor}); !ok || p.Written != 512 {
		t.Fatalf("payload por puntero: ok=%v p=%+v", ok, p)
	}
	if _, ok := progresoDeEvento(&application.CustomEvent{Data: "otra cosa"}); ok {
		t.Fatal("un payload desconocido no debería aceptarse")
	}
	if _, ok := progresoDeEvento(nil); ok {
		t.Fatal("un evento nil no debería aceptarse")
	}
}

// TestErrorDeEvento: `ErrorInfo` también viaja por valor.
func TestErrorDeEvento(t *testing.T) {
	valor := wailsupdater.ErrorInfo{Stage: wailsupdater.StageVerify, Message: "digest mismatch"}

	if info, ok := errorDeEvento(&application.CustomEvent{Data: valor}); !ok || info.Message != "digest mismatch" {
		t.Fatalf("payload por valor: ok=%v info=%+v", ok, info)
	}
	if info, ok := errorDeEvento(&application.CustomEvent{Data: &valor}); !ok || info.Message != "digest mismatch" {
		t.Fatalf("payload por puntero: ok=%v info=%+v", ok, info)
	}
}

// TestReleaseDeEvento: `Release` viaja como puntero.
func TestReleaseDeEvento(t *testing.T) {
	rel := &wailsupdater.Release{Version: "1.1.1"}

	if got, ok := releaseDeEvento(&application.CustomEvent{Data: rel}); !ok || got.Version != "1.1.1" {
		t.Fatalf("payload por puntero: ok=%v rel=%+v", ok, got)
	}
	if got, ok := releaseDeEvento(&application.CustomEvent{Data: *rel}); !ok || got.Version != "1.1.1" {
		t.Fatalf("payload por valor: ok=%v rel=%+v", ok, got)
	}
}
