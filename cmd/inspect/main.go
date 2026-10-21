package main

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

func main() {
	path := `D:\Mis Proyectos\Tauri\School Tracker\Backup_SchoolTracker_2026-10-20_23-07-56.db`
	conn, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil { fmt.Println("open:", err); return }
	defer conn.Close()
	rows, err := conn.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil { fmt.Println(err); return }
	var tablas []string
	for rows.Next() { var n string; rows.Scan(&n); tablas = append(tablas, n) }
	rows.Close()
	fmt.Println("tablas:", len(tablas))
	total := 0
	for _, t := range tablas {
		var c int
		conn.QueryRow("SELECT COUNT(*) FROM \"" + t + "\"").Scan(&c)
		total += c
		if c > 0 { fmt.Printf("   %-42s %d\n", t, c) }
	}
	fmt.Println("filas totales:", total)
}
