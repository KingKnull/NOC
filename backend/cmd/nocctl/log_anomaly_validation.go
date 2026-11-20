package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logintel"
)

func logAnomalyValidationCommand(args []string) error {
	flags := flag.NewFlagSet("log-anomaly-validate", flag.ContinueOnError)
	input := flags.String("input", "", "Reviewed normalized-event cohort JSON; no network or database access")
	output := flags.String("output", "", "New private JSON report; existing output is preserved")
	expected := flags.String("expected-sha256", "", "Optional expected input identity; this does not approve its labels")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("--input and --output are required; no positional arguments")
	}
	file, err := os.OpenFile(*input, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("cohort input unavailable")
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() > 32<<20 {
		return fmt.Errorf("cohort input must be a regular file of at most 32 MiB")
	}
	raw, err := io.ReadAll(io.LimitReader(file, (32<<20)+1))
	if err != nil || len(raw) > 32<<20 {
		return fmt.Errorf("cohort input exceeds its read budget")
	}
	after, err := file.Stat()
	if err != nil || !workloadInputStable(before, after) {
		return fmt.Errorf("cohort input changed while being read")
	}
	digest := sha256.Sum256(raw)
	inputHash := hex.EncodeToString(digest[:])
	if *expected != "" && *expected != inputHash {
		return fmt.Errorf("cohort input SHA256 differs")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var cohort logintel.AnomalyValidationCohort
	if err := decoder.Decode(&cohort); err != nil {
		return fmt.Errorf("invalid cohort JSON: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("cohort must contain exactly one JSON object")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	report, err := logintel.ValidateAnomalyCohort(ctx, cohort)
	if err != nil {
		return err
	}
	envelope := struct {
		InputSHA256 string                           `json:"input_sha256"`
		Report      logintel.AnomalyValidationReport `json:"report"`
	}{inputHash, report}
	encoded, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return err
	}
	if err := evidence.Write(*output, append(encoded, '\n')); err != nil {
		return err
	}
	fmt.Printf("Anomaly cohort report written: %d labeled windows, %d unclassified. Rates apply only to this declared dataset; operational qualification remains open.\n", len(report.Results), report.Unclassified)
	return nil
}
