package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"syscall"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/platform"
)

func telemetryWorkloadCommand(args []string) (bool, error) {
	flags := flag.NewFlagSet("telemetry-workload", flag.ContinueOnError)
	input := flags.String("input", "", "Complete declared telemetry workload JSON; no infrastructure is contacted")
	expected := flags.String("expected-sha256", "", "Optional exact input SHA256; this is an identity check, not approval")
	output := flags.String("output", "", "New private JSON analysis file; existing files are preserved")
	if err := flags.Parse(args); err != nil {
		return false, err
	}
	if flags.NArg() != 0 || *input == "" || *output == "" {
		return false, fmt.Errorf("--input and --output are required; no positional arguments")
	}
	file, err := os.OpenFile(*input, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false, fmt.Errorf("telemetry workload input unavailable")
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() > platform.MaxTelemetryWorkloadBytes {
		return false, fmt.Errorf("telemetry workload input must be a bounded regular file")
	}
	report, err := platform.AnalyzeTelemetryWorkload(file)
	if err != nil {
		return false, err
	}
	after, err := file.Stat()
	if err != nil || !workloadInputStable(before, after) {
		return false, fmt.Errorf("telemetry workload input changed during reading")
	}
	if *expected != "" && *expected != platform.Str(report, "input_sha256") {
		return false, fmt.Errorf("telemetry workload input SHA256 differs")
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return false, err
	}
	raw = append(raw, '\n')
	if err = evidence.Write(*output, raw); err != nil {
		return false, err
	}
	fit, _ := report["necessary_constraints_satisfied"].(bool)
	fmt.Printf("Declared telemetry model written; SHA256 %s; %d modeled constraints exceeded. Operational qualification remains open.\n", evidence.Hash(raw), platform.Num(report, "constraint_count"))
	return fit, nil
}

func workloadInputStable(before, after os.FileInfo) bool {
	a, okA := before.Sys().(*syscall.Stat_t)
	b, okB := after.Sys().(*syscall.Stat_t)
	return okA && okB && a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink &&
		a.Uid == b.Uid && a.Gid == b.Gid && a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}
