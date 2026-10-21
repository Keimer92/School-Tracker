package main

import (
	"encoding/json"
	"fmt"

	"schooltracker/internal/api"
)

func main() {
	svc := api.New()
	res, err := svc.Call(api.Request{Command: "d1_sync_all", Args: map[string]any{"source": "roundtrip-test"}})
	if err != nil { fmt.Println("ERROR:", err); return }
	b, _ := json.Marshal(res)
	fmt.Println(string(b)[:260])

	// leer el alumno local
	st, _ := svc.Call(api.Request{Command: "get_students", Args: map[string]any{}})
	bs, _ := json.Marshal(st)
	s := string(bs)
	if len(s) > 400 { s = s[:400] }
	fmt.Println("locales:", s)
}
