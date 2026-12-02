// Build-time only: collect upstream attribution from the exact Go module cache.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type module struct {
	Path, Version, Dir string
	Main               bool
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	if len(os.Args) != 2 {
		panic("one output directory required")
	}
	out := os.Args[1]
	must(os.MkdirAll(out, 0755))
	cmd := exec.Command("go", "list", "-deps", "-json", "./cmd/noc-api", "./cmd/noc-worker", "./cmd/nocctl", "./cmd/noc-neighbor-capture")
	raw, err := cmd.Output()
	must(err)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	records := []map[string]any{}
	seen := map[string]bool{}
	for {
		var pkg struct{ Module *module }
		err = decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		must(err)
		if pkg.Module == nil {
			continue
		}
		m := *pkg.Module
		if m.Main || seen[m.Path] {
			continue
		}
		seen[m.Path] = true
		if m.Dir == "" {
			panic("module source unavailable: " + m.Path)
		}
		entries, err := os.ReadDir(m.Dir)
		must(err)
		files := []string{}
		name := strings.NewReplacer("/", "_", "\\", "_").Replace(m.Path + "@" + m.Version)
		target := filepath.Join(out, name)
		must(os.MkdirAll(target, 0755))
		for _, entry := range entries {
			upper := strings.ToUpper(entry.Name())
			match := false
			for _, prefix := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS"} {
				if upper == prefix || strings.HasPrefix(upper, prefix+".") {
					match = true
				}
			}
			if !entry.Type().IsRegular() || !match {
				continue
			}
			data, err := os.ReadFile(filepath.Join(m.Dir, entry.Name()))
			must(err)
			must(os.WriteFile(filepath.Join(target, entry.Name()), data, 0644))
			files = append(files, entry.Name())
		}
		if len(files) == 0 {
			panic("upstream attribution unavailable: " + m.Path)
		}
		records = append(records, map[string]any{"module": m.Path, "version": m.Version, "files": files})
	}
	sort.Slice(records, func(i, j int) bool { return records[i]["module"].(string) < records[j]["module"].(string) })
	for _, name := range []string{"LICENSE", "PATENTS"} {
		data, err := os.ReadFile(filepath.Join(runtime.GOROOT(), name))
		must(err)
		must(os.MkdirAll(filepath.Join(out, "go-toolchain"), 0755))
		must(os.WriteFile(filepath.Join(out, "go-toolchain", name), data, 0644))
	}
	data, err := json.MarshalIndent(map[string]any{"scope": "Go module attribution; modules linked by the four shipped executables; not legal clearance", "toolchain": runtime.Version(), "modules": records}, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(out, "go-modules.json"), append(data, '\n'), 0644))
	fmt.Println("Collected Go attribution for", len(records), "modules")
}
