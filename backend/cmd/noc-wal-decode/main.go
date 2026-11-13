// Offline bounded native metric decoder. Input/output only; never opens a WAL.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"

	"noc.local/platform/internal/collectorwal"
)

func run(input io.Reader, output io.Writer, revision string) error {
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(revision) {
		return fmt.Errorf("invalid_revision")
	}
	limited := &io.LimitedReader{R: input, N: (64 << 20) + 1}
	reader := bufio.NewReader(limited)
	writer := json.NewEncoder(output)
	for count := 0; ; count++ {
		size, err := binary.ReadUvarint(reader)
		if err == io.EOF {
			return nil
		}
		if err != nil || size == 0 || size > collectorwal.MaxRecordBytes || count >= 100000 {
			return fmt.Errorf("invalid_native_frame")
		}
		raw := make([]byte, size)
		if _, err := io.ReadFull(reader, raw); err != nil || limited.N == 0 {
			return fmt.Errorf("native_input_budget_or_truncation")
		}
		metric, err := collectorwal.Decode(raw, revision)
		if err != nil {
			return err
		}
		if err := writer.Encode(metric); err != nil {
			return fmt.Errorf("native_output_unavailable")
		}
	}
}

func main() {
	revision := flag.String("revision", "", "Exact reviewed Telegraf 1.40.3 revision")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "invalid_arguments")
		os.Exit(2)
	}
	if err := run(os.Stdin, os.Stdout, *revision); err != nil {
		fmt.Fprintln(os.Stderr, "Native decode did not complete:", err)
		os.Exit(1)
	}
}
