package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// cmdSpec es la especificación compartida de comandos (comandos.json).
type cmdSpec struct {
	Comandos []struct {
		Nombre string         `json:"nombre"`
		Clave  string         `json:"clave"`
		Args   map[string]any `json:"args"`
	} `json:"comandos"`
}

// resultado es la respuesta de un comando en el volcado.
//
// Se guarda el sobre (ok/value) en vez del valor pelado para poder distinguir
// "el comando devolvió null" de "el comando falló".
type resultado struct {
	OK    bool   `json:"ok"`
	Value any    `json:"value"`
	Error string `json:"error,omitempty"`
}

func runDump(args []string) int {
	fs := flag.NewFlagSet("dump", flag.ContinueOnError)
	dbPath := fs.String("db", "", "ruta de la base SQLite temporal")
	fixturePath := fs.String("fixture", "", "ruta del fixture SQL compartido")
	specPath := fs.String("spec", "", "ruta de la especificación de comandos")
	outPath := fs.String("out", "", "ruta del JSON de salida")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *dbPath == "" || *fixturePath == "" || *specPath == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "faltan argumentos (--db, --fixture, --spec, --out)")
		return 2
	}

	// ── 1. Base temporal ────────────────────────────────────────────────
	// Se borra (y sus -wal/-shm) para que cada corrida parta de cero.
	for _, sufijo := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(*dbPath + sufijo)
	}
	if dir := filepath.Dir(*dbPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "no se pudo crear %q: %v\n", dir, err)
			return 1
		}
	}

	conn, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo abrir la base: %v\n", err)
		return 1
	}
	defer conn.Close()
	// Los handlers usan `db.Default()`: se les pasa esta misma conexión.
	db.SetDefaultConn(conn)

	// ── 2. Fixture compartido ────────────────────────────────────────────
	fixture, err := os.ReadFile(*fixturePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo leer el fixture: %v\n", err)
		return 1
	}
	if err := ejecutarScript(conn, string(fixture)); err != nil {
		fmt.Fprintf(os.Stderr, "falló el fixture: %v\n", err)
		return 1
	}

	// ── 3. Spec ─────────────────────────────────────────────────────────
	rawSpec, err := os.ReadFile(*specPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo leer la spec: %v\n", err)
		return 1
	}
	var spec cmdSpec
	if err := json.Unmarshal(rawSpec, &spec); err != nil {
		fmt.Fprintf(os.Stderr, "spec inválida: %v\n", err)
		return 1
	}

	// ── 4. Invocar los comandos ─────────────────────────────────────────
	svc := api.New()
	comandos := map[string]resultado{}
	for _, c := range spec.Comandos {
		// La clave identifica la invocación: por defecto es el nombre del
		// comando; si el mismo comando se invoca con argumentos distintos, la
		// spec le pone una "clave" propia.
		clave := c.Clave
		if clave == "" {
			clave = c.Nombre
		}
		if _, existe := comandos[clave]; existe {
			fmt.Fprintf(os.Stderr, "[paridad] clave duplicada en la spec: %q\n", clave)
			return 1
		}
		args := c.Args
		if args == nil {
			args = map[string]any{}
		}
		val, err := svc.Call(api.Request{Command: c.Nombre, Args: args})
		if err != nil {
			comandos[clave] = resultado{OK: false, Error: err.Error()}
			fmt.Fprintf(os.Stderr, "[paridad] %s → ERROR: %v\n", clave, err)
			continue
		}
		comandos[clave] = resultado{OK: true, Value: val}
	}

	// ── 5. Volcar ───────────────────────────────────────────────────────
	salida := map[string]any{"comandos": comandos}
	blob, err := json.MarshalIndent(salida, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo serializar: %v\n", err)
		return 1
	}
	if err := os.WriteFile(*outPath, blob, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo escribir %q: %v\n", *outPath, err)
		return 1
	}
	fmt.Printf("[paridad] Go: %d comandos → %s\n", len(comandos), *outPath)
	return 0
}

// ejecutarScript corre un script SQL sentencia por sentencia.
//
// `database/sql` no garantiza que un `Exec` con varios statements los ejecute
// todos (el driver puede cortar en el primero), así que se parte el script.
func ejecutarScript(conn *sql.DB, script string) error {
	for _, stmt := range partirSQL(script) {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := conn.Exec(stmt); err != nil {
			return fmt.Errorf("%.120q: %w", stmt, err)
		}
	}
	return nil
}

// partirSQL parte un script en statements respetando las comillas y
// descartando los comentarios de línea (`-- ...`).
func partirSQL(script string) []string {
	var (
		out       []string
		actual    strings.Builder
		enComilla bool
	)
	for _, linea := range strings.Split(script, "\n") {
		// Se saca el comentario de la línea (fuera de comillas).
		limpio := linea
		if !enComilla {
			if i := strings.Index(limpio, "--"); i >= 0 {
				limpio = limpio[:i]
			}
		}
		for _, r := range limpio {
			switch {
			case r == '\'':
				enComilla = !enComilla
				actual.WriteRune(r)
			case r == ';' && !enComilla:
				out = append(out, actual.String())
				actual.Reset()
			default:
				actual.WriteRune(r)
			}
		}
		actual.WriteRune('\n')
	}
	if strings.TrimSpace(actual.String()) != "" {
		out = append(out, actual.String())
	}
	return out
}
