package main

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"

	"schooltracker/internal/db"
)

func main() {
	conn, _ := sql.Open("sqlite", db.Path())
	defer conn.Close()
	var wu, sk, dev string
	conn.QueryRow("SELECT worker_url, school_key, device_id FROM d1_config WHERE id=1").Scan(&wu, &sk, &dev)
	fmt.Printf("d1_config -> worker=%q\n              schoolKey=%q\n", wu, sk)
	var ini string
	conn.QueryRow("SELECT value FROM app_meta WHERE key='initialized'").Scan(&ini)
	fmt.Println("app_meta.initialized =", ini)
	var e, n int
	conn.QueryRow("SELECT COUNT(*) FROM estudiante").Scan(&e)
	conn.QueryRow("SELECT COUNT(*) FROM nota").Scan(&n)
	fmt.Printf("estudiantes=%d notas=%d\n", e, n)
}
