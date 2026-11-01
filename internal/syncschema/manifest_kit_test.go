package syncschema

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// kitManifestPath locates the sync-kit instance manifest (the worker's half of
// the contract): "D:\Mis Proyectos\Core Station\..." from this package is
// four levels up (syncschema → internal → app → "Go + Wails v3").
func kitManifestPath() string {
	return filepath.Join("..", "..", "..", "..", "Core Station", "Cloudflare D1",
		"worker", "instances", "school-tracker", "sync.schema.json")
}

func TestManifestMatchesKitWorker(t *testing.T) {
	p := kitManifestPath()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Skip("sync-kit not found at", p)
	}
	var worker map[string]any
	if err := json.Unmarshal(raw, &worker); err != nil {
		t.Fatal(err)
	}
	app, err := Must().ManifestJSON("school-tracker")
	if err != nil {
		t.Fatal(err)
	}
	var mine map[string]any
	if err := json.Unmarshal(app, &mine); err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(mine)
	jb, _ := json.Marshal(worker)
	if string(ja) != string(jb) {
		t.Fatal("client registry and worker manifest drifted; regenerate with cmd/gen-manifest and redeploy")
	}
}
