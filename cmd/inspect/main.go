package main

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

func abrir(path string) *sql.DB {
	c, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		panic(err)
	}
	return c
}

func main() {
	orig := abrir(`D:\Mis Proyectos\Tauri\School Tracker\Backup_SchoolTracker_2026-10-20_23-07-56.db`)
	defer orig.Close()
	act := abrir(`C:\Users\Admin\AppData\Roaming\SchoolTracker\school.db`)
	defer act.Close()

	tablas := []string{"estudiante", "nota", "asistencia", "indicador", "criterio",
		"dia_sin_clases", "colegio", "grado", "seccion", "asignatura", "ano_lectivo",
		"corte_evaluativo", "configuracion_calificacion", "multiplicador_calificacion",
		"estudiante_retirado", "instrumento_plantilla", "colegio_grado", "app_settings"}

	fmt.Printf("%-32s %10s %10s %s\n", "TABLA", "ORIGINAL", "AHORA", "ESTADO")
	ok := true
	for _, t := range tablas {
		var a, b int
		orig.QueryRow(`SELECT COUNT(*) FROM "` + t + `"`).Scan(&a)
		act.QueryRow(`SELECT COUNT(*) FROM "` + t + `"`).Scan(&b)
		estado := "ok"
		if a != b {
			estado = "*** DIFERENTE ***"
			ok = false
		}
		fmt.Printf("%-32s %10d %10d %s\n", t, a, b, estado)
	}

	fmt.Println("\n--- ajustes guardados (de la app real) ---")
	rows, _ := act.Query(`SELECT key, value FROM app_settings`)
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		if len(v) > 220 {
			v = v[:220] + "..."
		}
		fmt.Printf("   %-14s %s\n", k, v)
	}
	rows.Close()

	fmt.Println("\n--- columnas nuevas agregadas por las migraciones ---")
	pr, _ := orig.Query(`SELECT name FROM pragma_table_info('indicador')`)
	var antes []string
	for pr.Next() {
		var n string
		pr.Scan(&n)
		antes = append(antes, n)
	}
	pr.Close()
	pa, _ := act.Query(`SELECT name FROM pragma_table_info('indicador')`)
	var ahora []string
	for pa.Next() {
		var n string
		pa.Scan(&n)
		ahora = append(ahora, n)
	}
	pa.Close()
	for _, n := range ahora {
		found := false
		for _, x := range antes {
			if x == n {
				found = true
			}
		}
		if !found {
			fmt.Println("   +", n)
		}
	}

	if ok {
		fmt.Println("\nRESULTADO: sin perdida de datos.")
	} else {
		fmt.Println("\nRESULTADO: HAY DIFERENCIAS")
	}
}
