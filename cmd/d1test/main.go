package main

import (
	"encoding/json"
	"fmt"

	"schooltracker/internal/api"
)

func main() {
	svc := api.New()
	res, err := svc.Call(api.Request{Command: "d1_sync_all", Args: map[string]any{
		"source": "migracion-nube-nueva",
		"full":   true,
	}})
	if err != nil { fmt.Println("ERROR:", err); return }
	b, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(b))

	st, err := svc.Call(api.Request{Command: "d1_remote_stats"})
	if err != nil { fmt.Println("stats ERROR:", err); return }
	b2, _ := json.MarshalIndent(st, "", "  ")
	fmt.Println(string(b2))
}
