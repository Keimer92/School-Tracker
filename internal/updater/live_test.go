package updater

import (
	"context"
	"os"
	"testing"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

// TestProviderCheckLive: comprueba el updater contra el WORKER REAL (la
// release publicada en el KV `RELEASES`).
//
// Es una prueba de RED: se salta salvo que se active con
// `SCHOOLTRACKER_TEST_UPDATER_LIVE=1`.
//
// Qué verifica:
//   - el manifiesto se descarga y se parsea;
//   - una version vieja de la app ve una release con artefacto para Windows;
//   - la version actual (la del manifiesto) no ve ninguna actualizacion.
func TestProviderCheckLive(t *testing.T) {
	if os.Getenv("SCHOOLTRACKER_TEST_UPDATER_LIVE") != "1" {
		t.Skip("prueba de red: se activa con SCHOOLTRACKER_TEST_UPDATER_LIVE=1")
	}

	p, err := NewProvider(ReleaseURL())
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	ctx := context.Background()

	// 1) Con una version inventada (muy vieja) tiene que haber actualizacion.
	rel, err := p.Check(ctx, wailsupdater.CheckRequest{
		CurrentVersion: "0.0.1", Platform: "windows", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if rel == nil {
		t.Fatal("se esperaba una release publicada en el worker")
	}
	t.Logf("release publicada: %s (%s)", rel.Version, rel.Name)
	if rel.Artifact.Filename == "" {
		t.Errorf("la release no trae artefacto: %+v", rel.Artifact)
	}
	if rel.Artifact.Size <= 0 {
		t.Errorf("el artefacto no trae tamano: %+v", rel.Artifact)
	}
	if rel.Verification == nil || len(rel.Verification.Digest) == 0 {
		t.Errorf("la release no trae digest para verificar el binario: %+v", rel.Verification)
	}

	// 2) Con la version actual no debe haber nada que actualizar.
	rel2, err := p.Check(ctx, wailsupdater.CheckRequest{
		CurrentVersion: rel.Version, Platform: "windows", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("Check (misma version): %v", err)
	}
	if rel2 != nil {
		t.Errorf("se esperaba nil con la misma version (%s), se obtuvo %+v", rel.Version, rel2)
	}

	// 3) La descarga real: el binario del worker tiene que coincidir con el
	// digest del manifiesto (si no, el updater no lo instalaria).
	var destino []byte
	var ultimo, total int64
	err = p.Download(ctx, rel, &escritor{buf: &destino}, func(written, tot int64) {
		ultimo, total = written, tot
	})
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if int64(len(destino)) != rel.Artifact.Size {
		t.Errorf("tamano descargado: %d, el manifiesto dice %d", len(destino), rel.Artifact.Size)
	}
	if ultimo != total || total != rel.Artifact.Size {
		t.Errorf("progreso: escrito=%d total=%d esperado=%d", ultimo, total, rel.Artifact.Size)
	}
	t.Logf("descargados %d bytes (sha256 verificado por el updater)", len(destino))
}
