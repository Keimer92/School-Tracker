package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// toleranciaFlotante es la tolerancia para los números de punto flotante.
//
// Los enteros y los flotantes "redondos" (0.85, 1.0, 40.0) tienen que dar
// EXACTAMENTE lo mismo; la tolerancia solo absorbe el error de representación
// binaria (1e-16 relativo), no diferencias de valor.
const toleranciaFlotante = 1e-9

// diferencia es una discrepancia entre la referencia Rust y la salida Go.
type diferencia struct {
	Comando string `json:"comando"`
	Ruta    string `json:"ruta"`
	Rust    string `json:"rust"`
	Go      string `json:"go"`
	Nota    string `json:"nota,omitempty"`
}

func runCompare(args []string) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	rutaRust := fs.String("rust", "", "JSON de la referencia Rust")
	rutaGo := fs.String("go", "", "JSON de la salida Go")
	salida := fs.String("out", "", "archivo opcional con el informe JSON")
	permitidos := fs.String("permitidos", "", "JSON opcional con las diferencias ya conocidas")
	estricto := fs.Bool("estricto", false, "falla también con las diferencias ya conocidas")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *rutaRust == "" || *rutaGo == "" {
		fmt.Fprintln(os.Stderr, "faltan argumentos (--rust, --go)")
		return 2
	}

	rust, err := leerDump(*rutaRust)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo leer la referencia Rust: %v\n", err)
		return 1
	}
	goOut, err := leerDump(*rutaGo)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo leer la salida Go: %v\n", err)
		return 1
	}

	var conocidas []permitida
	if *permitidos != "" {
		conocidas, err = leerPermitidas(*permitidos)
		if err != nil {
			fmt.Fprintf(os.Stderr, "no se pudo leer las diferencias conocidas: %v\n", err)
			return 1
		}
	}

	diffs, comparados := compararMap(rust, goOut, "")

	// Se separan las diferencias ya conocidas de las nuevas.
	var nuevas, yaSabidas []diferencia
	for _, d := range diffs {
		if esConocida(d, conocidas) {
			yaSabidas = append(yaSabidas, d)
		} else {
			nuevas = append(nuevas, d)
		}
	}

	// ── Informe ─────────────────────────────────────────────────────────
	fmt.Println()
	fmt.Println("════════════════════════════════════════════════════════════")
	fmt.Println("  PARIDAD Rust (referencia)  vs  Go (migración)")
	fmt.Println("════════════════════════════════════════════════════════════")
	fmt.Printf("  Comandos comparados: %d\n", comparados)
	fmt.Printf("  Diferencias nuevas:  %d\n", len(nuevas))
	fmt.Printf("  Diferencias conocidas: %d\n", len(yaSabidas))
	fmt.Println()

	for _, d := range yaSabidas {
		fmt.Printf("  ⚠ %s  [%s]  (diferencia conocida)\n", d.Comando, d.Ruta)
		fmt.Printf("      rust: %s\n", d.Rust)
		fmt.Printf("      go  : %s\n", d.Go)
		if m := motivoDe(d, conocidas); m != "" {
			fmt.Printf("      nota: %s\n", m)
		}
		fmt.Println()
	}

	if len(nuevas) == 0 {
		if len(yaSabidas) == 0 {
			fmt.Println("  ✔ Sin diferencias: la salida Go es IDÉNTICA a la de Rust.")
		} else {
			fmt.Println("  ✔ Sin diferencias NUEVAS (solo las ya conocidas y documentadas).")
		}
		fmt.Println("════════════════════════════════════════════════════════════")
		if *estricto && len(yaSabidas) > 0 {
			return 1
		}
		return 0
	}

	for _, d := range nuevas {
		fmt.Printf("  ✘ %s  [%s]\n", d.Comando, d.Ruta)
		fmt.Printf("      rust: %s\n", d.Rust)
		fmt.Printf("      go  : %s\n", d.Go)
		if d.Nota != "" {
			fmt.Printf("      nota: %s\n", d.Nota)
		}
		fmt.Println()
	}
	fmt.Println("════════════════════════════════════════════════════════════")

	if *salida != "" {
		informe := map[string]any{
			"comandosComparados":   comparados,
			"diferenciasNuevas":    nuevas,
			"diferenciasConocidas": yaSabidas,
		}
		blob, _ := json.MarshalIndent(informe, "", "  ")
		if err := os.WriteFile(*salida, blob, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "no se pudo escribir el informe: %v\n", err)
		}
	}
	return 1
}

// permitida es una diferencia ya conocida y documentada.
type permitida struct {
	Comando string `json:"comando"`
	Ruta    string `json:"ruta"`
	Motivo  string `json:"motivo"`
}

// leerPermitidas carga la lista de diferencias conocidas.
func leerPermitidas(ruta string) ([]permitida, error) {
	blob, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Diferencias []permitida `json:"diferencias"`
	}
	if err := json.Unmarshal(blob, &doc); err != nil {
		return nil, err
	}
	return doc.Diferencias, nil
}

// esConocida dice si una diferencia ya está en la lista documentada.
func esConocida(d diferencia, conocidas []permitida) bool {
	for _, k := range conocidas {
		if !mismoComando(k.Comando, d.Comando) {
			continue
		}
		if k.Ruta == "" || k.Ruta == d.Ruta || strings.HasPrefix(d.Ruta, k.Ruta) {
			return true
		}
	}
	return false
}

// motivoDe devuelve el motivo documentado de una diferencia conocida.
func motivoDe(d diferencia, conocidas []permitida) string {
	for _, k := range conocidas {
		if mismoComando(k.Comando, d.Comando) && (k.Ruta == "" || k.Ruta == d.Ruta || strings.HasPrefix(d.Ruta, k.Ruta)) {
			return k.Motivo
		}
	}
	return ""
}

// mismoComando compara el nombre del comando, ignorando el sufijo de la
// clave ("get_grados_by_colegio#colegio2" es el mismo comando que
// "get_grados_by_colegio").
func mismoComando(a, b string) bool {
	return baseComando(a) == baseComando(b)
}

// baseComando saca el sufijo de la clave.
func baseComando(clave string) string {
	if i := strings.Index(clave, "#"); i >= 0 {
		return clave[:i]
	}
	return clave
}

// leerDump lee un volcado {"comandos": {...}} y devuelve el mapa de comandos.
func leerDump(ruta string) (map[string]any, error) {
	blob, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(blob, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", ruta, err)
	}
	comandos, ok := doc["comandos"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: no tiene la clave 'comandos'", ruta)
	}
	return comandos, nil
}

// compararMap compara dos mapas de comandos y devuelve las diferencias.
func compararMap(rust, goOut map[string]any, prefijo string) ([]diferencia, int) {
	var (
		diffs      []diferencia
		comparados int
	)

	nombres := map[string]bool{}
	for k := range rust {
		nombres[k] = true
	}
	for k := range goOut {
		nombres[k] = true
	}

	orden := make([]string, 0, len(nombres))
	for k := range nombres {
		orden = append(orden, k)
	}
	sort.Strings(orden)

	for _, nombre := range orden {
		vRust, okR := rust[nombre]
		vGo, okG := goOut[nombre]
		switch {
		case !okR:
			diffs = append(diffs, diferencia{
				Comando: nombre,
				Ruta:    "(comando)",
				Rust:    "(ausente)",
				Go:      resumen(vGo),
				Nota:    "el comando existe en Go pero no en la referencia Rust",
			})
			continue
		case !okG:
			diffs = append(diffs, diferencia{
				Comando: nombre,
				Ruta:    "(comando)",
				Rust:    resumen(vRust),
				Go:      "(ausente)",
				Nota:    "el comando no está implementado en Go",
			})
			continue
		}
		comparados++
		diffs = append(diffs, compararValor(nombre, vRust, vGo, "")...)
	}
	return diffs, comparados
}

// compararValor compara recursivamente dos valores JSON.
//
// Tolerancia:
//   - Números: igualdad exacta, salvo flotantes (|a-b| <= 1e-9 * max(1,|a|)).
//   - Cadenas, booleanos: igualdad exacta.
//   - null: null debe coincidir con null. `null` NO es igual a `0`.
//   - Listas: mismo largo y MISMO orden (el frontend asume el orden).
//   - Objetos: mismas claves.
func compararValor(comando string, a, b any, ruta string) []diferencia {
	var diffs []diferencia

	switch va := a.(type) {
	case map[string]any:
		vb, ok := b.(map[string]any)
		if !ok {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b),
				Nota: "tipo distinto (objeto vs otro)"}}
		}
		claves := map[string]bool{}
		for k := range va {
			claves[k] = true
		}
		for k := range vb {
			claves[k] = true
		}
		orden := make([]string, 0, len(claves))
		for k := range claves {
			orden = append(orden, k)
		}
		sort.Strings(orden)
		for _, k := range orden {
			ca, okA := va[k]
			cb, okB := vb[k]
			rutaHijo := ruta + "." + k
			switch {
			case !okA:
				diffs = append(diffs, diferencia{Comando: comando, Ruta: rutaHijo,
					Rust: "(ausente)", Go: resumen(cb), Nota: "campo que solo existe en Go"})
			case !okB:
				diffs = append(diffs, diferencia{Comando: comando, Ruta: rutaHijo,
					Rust: resumen(ca), Go: "(ausente)", Nota: "campo que solo existe en Rust"})
			default:
				diffs = append(diffs, compararValor(comando, ca, cb, rutaHijo)...)
			}
		}
		return diffs

	case []any:
		vb, ok := b.([]any)
		if !ok {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b),
				Nota: "tipo distinto (lista vs otro)"}}
		}
		if len(va) != len(vb) {
			diffs = append(diffs, diferencia{Comando: comando, Ruta: ruta,
				Rust: fmt.Sprintf("lista de %d elementos", len(va)),
				Go:   fmt.Sprintf("lista de %d elementos", len(vb)),
				Nota: "distinto número de elementos"})
		}
		n := len(va)
		if len(vb) < n {
			n = len(vb)
		}
		for i := 0; i < n; i++ {
			diffs = append(diffs, compararValor(comando, va[i], vb[i], fmt.Sprintf("%s[%d]", ruta, i))...)
		}
		return diffs

	case nil:
		if b != nil {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: "null", Go: resumen(b),
				Nota: "null no es equivalente a un valor"}}
		}
		return nil

	case bool:
		vb, ok := b.(bool)
		if !ok || va != vb {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b)}}
		}
		return nil

	case string:
		vb, ok := b.(string)
		if !ok || va != vb {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b)}}
		}
		return nil

	case float64:
		vb, ok := b.(float64)
		if !ok {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b),
				Nota: "tipo distinto (número vs otro)"}}
		}
		if !iguales(va, vb) {
			return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b)}}
		}
		return nil

	default:
		return []diferencia{{Comando: comando, Ruta: ruta, Rust: resumen(a), Go: resumen(b),
			Nota: fmt.Sprintf("tipo no soportado: %T", a)}}
	}
}

// iguales compara dos flotantes con la tolerancia definida.
func iguales(a, b float64) bool {
	if a == b {
		return true
	}
	diff := math.Abs(a - b)
	return diff <= toleranciaFlotante*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

// resumen deja un valor listo para imprimir (JSON compacto, con recorte).
func resumen(v any) string {
	if v == nil {
		return "null"
	}
	blob, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	s := string(blob)
	if len(s) > 220 {
		s = s[:220] + "…"
	}
	return s
}
