// Explicit synthetic journal-shaped workload helper for an isolated disposable
// container. This is NOT journald and must never replace a host's journalctl.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func main() {
	after := ""
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "--after-cursor=") {
			after = strings.TrimPrefix(arg, "--after-cursor=")
		}
	}
	f, err := os.Open("/lab/journal.jsonl")
	if err != nil {
		os.Exit(2)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), 65536)
	found := after == ""
	for s.Scan() {
		var record struct {
			Cursor string `json:"__CURSOR"`
		}
		if json.Unmarshal(s.Bytes(), &record) != nil {
			os.Exit(3)
		}
		if !found {
			if record.Cursor == after {
				found = true
			}
			continue
		}
		fmt.Println(s.Text())
	}
	if s.Err() != nil || !found {
		os.Exit(4)
	}
}
