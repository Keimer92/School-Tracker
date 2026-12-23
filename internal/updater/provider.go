package updater

// Proveedor de actualizaciones: implementa `updater.Provider` de Wails v3
// contra un MANIFIESTO de releases publicado en una URL.
//
// ── Por qué un manifiesto propio y no la API de GitHub ──
//
// La API de releases de GitHub ya la usaba el frontend del proyecto Tauri.
// Acá se mueve el control a Go (que es donde vive el `pkg/updater` de Wails),
// así que el manifiesto tiene que poder ser el JSON de la API de GitHub… pero
// también un archivo estático propio, para no depender de la API.
//
// Por eso el parser acepta las DOS formas:
//
//   1. Forma "School Tracker" (recomendada, es la que hay que publicar):
//
//      {
//        "version": "1.2.0",
//        "name": "School Tracker 1.2.0",
//        "notes": "Notas de la release en markdown",
//        "publishedAt": "2026-10-20T12:00:00Z",
//        "url": "https://github.com/<repo>/releases/tag/v1.2.0",
//        "artifacts": [
//          {
//            "url": "https://.../school-tracker.exe",
//            "filename": "school-tracker.exe",
//            "platform": "windows",
//            "arch": "amd64",
//            "size": 12345678,
//            "sha256": "hexadecimal del digest"
//          }
//        ]
//      }
//
//   2. Forma "GitHub Releases" (lo que devuelve `api.github.com/…/releases/latest`):
//      usa `tag_name`, `body`, `html_url`, `published_at` y `assets[]`.
//
// En los dos casos `platform` y `arch` son OPCIONALES: si faltan, se deducen
// del nombre del archivo (`.exe` → windows, `.apk` → android, `x64` → amd64…),
// que es como se llaman los artefactos en la práctica.
//
// ⚠️ En Windows el artefacto tiene que ser el BINARIO PURO (`school-tracker.exe`),
// NO el instalador NSIS: el `pkg/updater` de Wails no ejecuta el archivo
// descargado, lo COPIA en el lugar del binario que está corriendo y recién
// después relanza la app. Un `.exe` de instalador no sirve para eso.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

// claves de Metadata donde el proveedor guarda los datos que el `Release`
// estándar no tiene (la URL de descarga y la URL pública de la release).
const (
	claveURLArtifacto = "schooltracker.artifact.url"
	claveURLRelease   = "schooltracker.release.url"
)

// Provider implementa `updater.Provider` contra un manifiesto de releases.
type Provider struct {
	url    string
	client *http.Client
}

// NewProvider crea el proveedor. La URL debe ser la del manifiesto.
func NewProvider(url string) (*Provider, error) {
	if strings.TrimSpace(url) == "" {
		return nil, errors.New("updater: la URL del manifiesto está vacía")
	}
	return &Provider{
		url:    url,
		client: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// Name implementa `updater.Provider`.
func (p *Provider) Name() string { return "school-tracker" }

// Check implementa `updater.Provider`.
//
// Devuelve (nil, nil) cuando la app ya está al día (o cuando el manifiesto
// todavía no existe: 404/204), para que el `Updater` lo reporte como
// "up-to-date" en vez de como error.
func (p *Provider) Check(ctx context.Context, req wailsupdater.CheckRequest) (*wailsupdater.Release, error) {
	cuerpo, err := p.descargarManifiesto(ctx)
	if err != nil {
		return nil, err
	}
	// cuerpo == nil → todavía no hay manifiesto publicado: no hay actualización.
	if cuerpo == nil {
		return nil, nil
	}

	man, err := parseManifiesto(cuerpo)
	if err != nil {
		return nil, err
	}

	version := sinPrefijoV(man.Version)
	if version == "" {
		return nil, errors.New("updater: el manifiesto no trae versión")
	}
	if !esMasNueva(version, req.CurrentVersion) {
		return nil, nil
	}

	art, ok := elegirArtifacto(man.Artifacts, req.Platform, req.Arch)
	if !ok {
		return nil, fmt.Errorf("updater: la release %s no tiene artefacto para %s/%s",
			version, req.Platform, req.Arch)
	}

	rel := &wailsupdater.Release{
		Version: version,
		Name:    man.Name,
		Notes:   man.Notes,
		Artifact: wailsupdater.Artifact{
			Filename: art.Filename,
			Filetype: tipoArchivo(art.Filename),
			Size:     art.Size,
			Platform: req.Platform,
			Arch:     req.Arch,
		},
		Metadata: map[string]any{
			claveURLArtifacto: art.URL,
			claveURLRelease:   man.URL,
		},
	}

	if t := parseFecha(man.PublishedAt); !t.IsZero() {
		rel.PublishedAt = t
	}

	// Verificación por digest: si el manifiesto trae el sha256 del archivo, el
	// `pkg/updater` lo comprueba contra el hash que calcula durante la
	// descarga. Si no coincide, la actualización se rechaza.
	if art.SHA256 != "" {
		digest, err := hex.DecodeString(art.SHA256)
		if err != nil {
			return nil, fmt.Errorf("updater: sha256 inválido en el manifiesto: %w", err)
		}
		rel.Verification = &wailsupdater.Verification{
			DigestAlgo: "sha256",
			Digest:     digest,
		}
	}

	return rel, nil
}

// Download implementa `updater.Provider`: baja el artefacto a `dst`.
func (p *Provider) Download(ctx context.Context, rel *wailsupdater.Release, dst io.Writer, onProgress func(int64, int64)) error {
	if rel == nil || rel.Metadata == nil {
		return errors.New("updater: la release no tiene metadata")
	}
	url, _ := rel.Metadata[claveURLArtifacto].(string)
	if url == "" {
		return errors.New("updater: la release no tiene URL de artefacto")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("updater: descarga fallida: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("updater: descarga fallida: HTTP %d", resp.StatusCode)
	}

	total := rel.Artifact.Size
	if total == 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	var escritos int64
	buf := make([]byte, 64*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
			escritos += int64(n)
			if onProgress != nil {
				onProgress(escritos, total)
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

// descargarManifiesto hace el GET del manifiesto. Devuelve (nil, nil) cuando el
// servidor responde 204/404 (todavía no hay nada publicado).
func (p *Provider) descargarManifiesto(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "school-tracker-updater")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("updater: no se pudo consultar el manifiesto: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNoContent, resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, fmt.Errorf("updater: el manifiesto respondió HTTP %d", resp.StatusCode)
	}

	cuerpo, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	return cuerpo, nil
}

// ---------------------------------------------------------------------------
// Manifiesto
// ---------------------------------------------------------------------------

// artefacto es un binario descargable de una release.
type artefacto struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

// manifiesto acepta las dos formas documentadas arriba.
type manifiesto struct {
	// Forma "School Tracker".
	Version     string      `json:"version"`
	Name        string      `json:"name"`
	Notes       string      `json:"notes"`
	PublishedAt string      `json:"publishedAt"`
	URL         string      `json:"url"`
	Artifacts   []artefacto `json:"artifacts"`

	// Forma "GitHub Releases".
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	GHPublished string    `json:"published_at"`
	GHAssets    []ghAsset `json:"assets"`
}

// ghAsset es un asset de la API de releases de GitHub.
type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// parseManifiesto normaliza las dos formas a una sola estructura.
func parseManifiesto(cuerpo []byte) (manifiesto, error) {
	var m manifiesto
	if err := json.Unmarshal(cuerpo, &m); err != nil {
		return manifiesto{}, fmt.Errorf(
			"updater: el manifiesto no es JSON válido (¿la URL apunta al JSON de la release?): %w", err)
	}

	// Forma GitHub: hay que traducir `assets` a `artifacts`.
	if m.TagName != "" && len(m.Artifacts) == 0 {
		m.Version = m.TagName
		if m.Notes == "" {
			m.Notes = m.Body
		}
		if m.URL == "" {
			m.URL = m.HTMLURL
		}
		if m.PublishedAt == "" {
			m.PublishedAt = m.GHPublished
		}
		if m.Name == "" {
			m.Name = m.TagName
		}
		for _, a := range m.GHAssets {
			m.Artifacts = append(m.Artifacts, artefacto{
				URL:      a.BrowserDownloadURL,
				Filename: a.Name,
				Size:     a.Size,
			})
		}
	}

	if m.Version == "" {
		return manifiesto{}, errors.New("updater: el manifiesto no trae versión")
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Elección del artefacto
// ---------------------------------------------------------------------------

// elegirArtifacto se queda con el binario que corresponde a la plataforma y la
// arquitectura corriendo.
//
// Reglas:
//   - la plataforma tiene que coincidir (declarada o deducida del nombre);
//   - la arquitectura tiene que coincidir, pero un artefacto "universal" (sin
//     arquitectura) sirve para cualquiera;
//   - entre los candidatos se prefiere el que DECLARA su plataforma/arquitectura
//     (es más explícito) y, en Windows, el `.exe` por sobre el `.msi`.
//
// El orden del manifiesto manda en caso de empate.
func elegirArtifacto(arts []artefacto, platform, arch string) (artefacto, bool) {
	var mejor artefacto
	puntaje := -1

	for _, a := range arts {
		if a.URL == "" {
			continue
		}

		plat := strings.ToLower(strings.TrimSpace(a.Platform))
		declaradaPlat := plat != ""
		if plat == "" {
			plat = inferPlataforma(a.Filename)
		}
		if plat == "" || !plataformaCoincide(plat, platform) {
			continue
		}

		arq := strings.ToLower(strings.TrimSpace(a.Arch))
		declaradaArq := arq != ""
		if arq == "" {
			arq = inferArquitectura(a.Filename)
		}
		if arq != "" && !arquitecturaCoincide(arq, arch) {
			continue
		}

		p := 0
		if declaradaPlat {
			p += 4
		} else if plat != "" {
			p += 2
		} else {
			p++
		}
		if declaradaArq {
			p += 4
		} else if arq != "" {
			p += 2
		} else {
			// Sin arquitectura (universal): sirve para cualquiera, pero es la
			// opción menos específica, así que pierde contra una que sí dice
			// para qué arquitectura es.
			p++
		}
		// En Windows el `.exe` es el que se puede copiar encima del binario
		// que está corriendo; el `.msi` es un instalador y no sirve. El
		// instalador NSIS tampoco: el release de GitHub sube ambos y el
		// `pkg/updater` copiaría el instalador sobre `school-tracker.exe`.
		if platform == "windows" {
			low := strings.ToLower(a.Filename)
			if strings.Contains(low, "installer") || strings.Contains(low, "setup") {
				continue
			}
			if strings.EqualFold(tipoArchivo(a.Filename), "exe") {
				p += 1
			}
		}

		if p > puntaje {
			puntaje = p
			mejor = a
		}
	}

	if puntaje < 0 {
		return artefacto{}, false
	}
	if mejor.Filename == "" {
		mejor.Filename = nombreDesdeURL(mejor.URL)
	}
	return mejor, true
}

// inferPlataforma deduce el SO a partir del nombre del archivo.
func inferPlataforma(nombre string) string {
	n := strings.ToLower(nombre)
	switch {
	case strings.HasSuffix(n, ".exe"), strings.HasSuffix(n, ".msi"):
		return "windows"
	case strings.HasSuffix(n, ".apk"), strings.HasSuffix(n, ".aab"):
		return "android"
	case strings.HasSuffix(n, ".dmg"), strings.HasSuffix(n, ".pkg"):
		return "darwin"
	case strings.HasSuffix(n, ".appimage"), strings.HasSuffix(n, ".deb"), strings.HasSuffix(n, ".rpm"):
		return "linux"
	}
	return ""
}

// inferArquitectura deduce la arquitectura a partir del nombre del archivo.
func inferArquitectura(nombre string) string {
	n := strings.ToLower(nombre)
	switch {
	case strings.Contains(n, "universal"), strings.Contains(n, "any"):
		return ""
	case strings.Contains(n, "x86_64"), strings.Contains(n, "amd64"), strings.Contains(n, "x64"):
		return "amd64"
	case strings.Contains(n, "aarch64"), strings.Contains(n, "arm64"):
		return "arm64"
	case strings.Contains(n, "i386"), strings.Contains(n, "386"):
		return "386"
	case strings.Contains(n, "x86"):
		// OJO: va después de "x86_64", que también contiene "x86".
		return "386"
	}
	return ""
}

// plataformaCoincide compara el SO publicado con el que corre la app.
func plataformaCoincide(publicada, actual string) bool {
	p, a := strings.ToLower(publicada), strings.ToLower(actual)
	if p == a {
		return true
	}
	switch a {
	case "windows":
		return p == "win" || p == "win32" || p == "win64"
	case "darwin":
		return p == "macos" || p == "mac" || p == "osx"
	}
	return false
}

// arquitecturaCoincide compara la arquitectura publicada con la actual.
func arquitecturaCoincide(publicada, actual string) bool {
	p, a := strings.ToLower(publicada), strings.ToLower(actual)
	if p == a {
		return true
	}
	switch a {
	case "amd64":
		return p == "x86_64" || p == "x64"
	case "arm64":
		return p == "aarch64"
	case "386":
		return p == "i386" || p == "x86" || p == "ia32"
	}
	return false
}

// tipoArchivo devuelve la extensión en minúsculas (sin el punto).
func tipoArchivo(nombre string) string {
	i := strings.LastIndex(nombre, ".")
	if i < 0 {
		return ""
	}
	return strings.ToLower(nombre[i+1:])
}

// nombreDesdeURL saca el nombre del archivo de una URL.
func nombreDesdeURL(u string) string {
	u = strings.SplitN(u, "?", 2)[0]
	if i := strings.LastIndex(u, "/"); i >= 0 && i+1 < len(u) {
		return u[i+1:]
	}
	return u
}

// ---------------------------------------------------------------------------
// Versiones
// ---------------------------------------------------------------------------

// sinPrefijoV saca el `v` inicial de un tag (`v1.2.0` → `1.2.0`).
func sinPrefijoV(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == 'v' || v[0] == 'V') {
		return v[1:]
	}
	return v
}

// numerosVersion extrae los números de una versión (`1.2.0-beta.3` → [1,2,0,3]).
func numerosVersion(v string) []int {
	partes := strings.FieldsFunc(v, func(r rune) bool {
		return r < '0' || r > '9'
	})
	out := make([]int, 0, len(partes))
	for _, p := range partes {
		n, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

// esMasNueva dice si `a` es más nueva que `b` (comparación numérica por
// partes). Empate o versiones no parseables → false (no se molesta al usuario).
func esMasNueva(a, b string) bool {
	na, nb := numerosVersion(a), numerosVersion(b)
	if len(na) == 0 || len(nb) == 0 {
		return false
	}
	n := len(na)
	if len(nb) > n {
		n = len(nb)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(na) {
			x = na[i]
		}
		if i < len(nb) {
			y = nb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// parseFecha parsea una fecha RFC3339 (o vacía).
func parseFecha(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}
