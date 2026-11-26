// Package api expone los comandos de dominio de School Tracker al frontend.
//
// DISEÑO (decisión clave de la migración):
//
// En vez de un método Go por comando Tauri (~200), hay UN punto de entrada
// (`Service.Call`) que despacha por nombre. Esto permite portar de a uno:
//
//   - se agrega un handler en Go y el frontend NO se toca;
//   - el frontend puede seguir invocando los nombres que ya usaba
//     ("get_students", "save_asistencia", …) sin cambios;
//   - los comandos aún no portados fallan con un error explícito en vez de
//     romper la app en silencio.
//
// Cuando la migración termine, cada handler implementará su parte de
// `internal/db`, `internal/d1`, `internal/drive`, etc.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

// Request es la petición que llega desde el frontend.
type Request struct {
	Command string         `json:"command"`
	Args    map[string]any `json:"args"`
}

// Handler implementa un comando.
type Handler func(ctx context.Context, args map[string]any) (any, error)

// Service es el despachador de comandos.
type Service struct {
	mu       sync.RWMutex
	handlers map[string]Handler
}

// New crea el servicio con los comandos de plataforma ya registrados.
func New() *Service {
	s := &Service{handlers: map[string]Handler{}}
	registerPlatform(s)
	registerDashboard(s)
	registerAttendance(s)
	registerGrades(s)
	registerDomain(s)
	registerCatalog(s)
	registerPeriodoAnoLectivo(s)
	registerAnoCortes(s)
	registerStudents(s)
	registerEstudianteCortes(s)
	registerAppCmds(s)
	registerReports(s)
	registerDrive(s)
	registerAndroid(s)
	registerUpdater(s)
	registerSeed(s)
	registerD1(s)
	registerDeepLink(s)
	return s
}

// Register agrega un handler. Pensado para que `internal/db`, `internal/d1`,
// etc. registren sus propios comandos al construirse.
func (s *Service) Register(command string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[command] = h
}

// Commands devuelve la lista de comandos implementados (para diagnóstico).
func (s *Service) Commands() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.handlers))
	for c := range s.handlers {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Call es el ÚNICO método que el frontend invoca.
//
// La respuesta es `any` a propósito: Wails la serializa a JSON, así que cada
// handler puede devolver la forma que necesite (un slice de structs, un map, un
// escalar) sin boxing artificial en el lado TypeScript.
func (s *Service) Call(req Request) (any, error) {
	s.mu.RLock()
	h, ok := s.handlers[req.Command]
	s.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf(
			"comando %q no implementado todavía (registralo en internal/api)",
			req.Command,
		)
	}
	if req.Args == nil {
		req.Args = map[string]any{}
	}
	return h(context.Background(), req.Args)
}

// ---------------------------------------------------------------------------
// Utilidades para decodificar argumentos
// ---------------------------------------------------------------------------

// Decode convierte el mapa de argumentos en un struct tipado.
// Se usa json.Marshal + json.Unmarshal para no repetir el mapeo a mano.
func Decode[T any](args map[string]any, out *T) error {
	raw, err := json.Marshal(args)
	if err != nil {
		return fmt.Errorf("args inválidos: %w", err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("args inválidos: %w", err)
	}
	return nil
}

// StringArg devuelve un argumento string.
func StringArg(args map[string]any, key string) (string, error) {
	v, ok := args[key]
	if !ok {
		return "", fmt.Errorf("falta el argumento %q", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("el argumento %q debe ser texto", key)
	}
	return s, nil
}

// BoolArg devuelve un argumento bool.
func BoolArg(args map[string]any, key string) (bool, error) {
	v, ok := args[key]
	if !ok {
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("el argumento %q debe ser booleano", key)
	}
	return b, nil
}
