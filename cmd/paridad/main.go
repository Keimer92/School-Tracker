// Comando `paridad`: genera la referencia de la implementación Go y la
// compara contra la referencia de la implementación Rust.
//
//	paridad dump    --db <base.db> --fixture <fixture.sql> --spec <comandos.json> --out <salida.json>
//	paridad compare --rust <rust.json> --go <go.json>
//
// `dump` crea una base SQLite TEMPORAL, le aplica el esquema, las
// migraciones y el fixture compartido, y luego invoca cada comando de la
// especificación por el MISMO punto de entrada que usa el frontend
// (`api.Service.Call`), volcando la respuesta a JSON.
//
// `compare` lee los dos JSON y los compara campo por campo con una tolerancia
// definida (ver compare.go). Sale con código 1 si hay diferencias.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		uso()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "dump":
		os.Exit(runDump(os.Args[2:]))
	case "compare":
		os.Exit(runCompare(os.Args[2:]))
	case "-h", "--help", "help":
		uso()
	default:
		fmt.Fprintf(os.Stderr, "subcomando desconocido: %q\n\n", os.Args[1])
		uso()
		os.Exit(2)
	}
}

func uso() {
	fmt.Fprint(os.Stderr, `Uso:
  paridad dump    --db <base.db> --fixture <fixture.sql> --spec <comandos.json> --out <salida.json>
  paridad compare --rust <rust.json> --go <go.json>

El generador de la referencia Rust vive en el proyecto original (copia en la
carpeta temporal) y se compila con:
  cargo run --offline --bin paridad_dump -- --db <base.db> --fixture <fixture.sql> --spec <comandos.json> --out <rust.json>
`)
}
