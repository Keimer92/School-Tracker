package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"schooltracker/internal/platform"
)

// Version de la aplicación (la inyecta main.go al construir el servicio).
var Version = "0.1.0"

// registerPlatform registra los comandos de sistema que necesita la fachada
// (`bridge.fs`, `bridge.path`, `bridge.app`).
//
// Estos NO son comandos de dominio: son las primitivas de plataforma que en
// Tauri venían de los plugins (fs/path/app). En Wails no existe plugin de
// filesystem, así que el acceso a disco vive en Go.
func registerPlatform(s *Service) {
	// --- filesystem ---

	s.Register("fs_write_file", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path          string `json:"path"`
			ContentBase64 string `json:"contentBase64"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		data, err := base64.StdEncoding.DecodeString(a.ContentBase64)
		if err != nil {
			return nil, fmt.Errorf("contenido base64 inválido: %w", err)
		}
		if dir := filepath.Dir(a.Path); dir != "" {
			if err := platform.EnsureDir(dir); err != nil {
				return nil, err
			}
		}
		return nil, os.WriteFile(a.Path, data, 0o644)
	})

	s.Register("fs_read_file_base64", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return base64.StdEncoding.EncodeToString(data), nil
	})

	s.Register("fs_mkdir", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path      string `json:"path"`
			Recursive bool   `json:"recursive"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if a.Recursive {
			return nil, platform.EnsureDir(a.Path)
		}
		return nil, os.Mkdir(a.Path, 0o755)
	})

	s.Register("fs_copy_file", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if dir := filepath.Dir(a.To); dir != "" {
			if err := platform.EnsureDir(dir); err != nil {
				return nil, err
			}
		}
		return nil, copyFile(a.From, a.To)
	})

	s.Register("fs_exists", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		_, statErr := os.Stat(path)
		return statErr == nil, nil
	})

	// --- rutas ---

	s.Register("path_document_dir", func(_ context.Context, _ map[string]any) (any, error) {
		return platform.DocumentsDir(), nil
	})

	s.Register("path_app_data_dir", func(_ context.Context, _ map[string]any) (any, error) {
		return platform.AppDataDir(), nil
	})

	s.Register("path_cache_dir", func(_ context.Context, _ map[string]any) (any, error) {
		return platform.CacheDir(), nil
	})

	s.Register("path_join", func(_ context.Context, args map[string]any) (any, error) {
		raw, _ := args["parts"].([]any)
		parts := make([]string, 0, len(raw))
		for _, p := range raw {
			if s, ok := p.(string); ok {
				parts = append(parts, s)
			}
		}
		return platform.JoinPath(parts...), nil
	})

	s.Register("open_path", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		return nil, platform.OpenPath(path)
	})

	s.Register("app_version", func(_ context.Context, _ map[string]any) (any, error) {
		return Version, nil
	})

	s.Register("app_info", func(_ context.Context, _ map[string]any) (any, error) {
		return map[string]any{
			"version":   Version,
			"goos":      runtime.GOOS,
			"goarch":    runtime.GOARCH,
			"appData":   platform.AppDataDir(),
			"documents": platform.DocumentsDir(),
			"cache":     platform.CacheDir(),
		}, nil
	})
}

// copyFile copia un archivo (con soporte de streaming, para archivos grandes).
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
