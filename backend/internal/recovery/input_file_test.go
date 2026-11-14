package recovery

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Run each read boundary in a separate process so a blocking open of an
// untrusted FIFO cannot hang the entire regression suite or leak a goroutine.
func TestRecoveryInputsRejectFIFOWithoutWriter(t *testing.T) {
	if input := os.Getenv("NOC_RECOVERY_FIFO_CASE"); input != "" {
		path := os.Getenv("NOC_RECOVERY_FIFO_PATH")
		var err error
		switch input {
		case "archive":
			_, _, err = archiveOpen(path)
		case "ciphertext":
			_, _, err = ciphertextOpen(path)
		case "key":
			_, err = ReadStorageKey(path)
		default:
			t.Fatal("invalid FIFO regression input")
		}
		if err == nil {
			t.Fatal("protected recovery input accepted a FIFO")
		}
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"archive", "ciphertext", "key"} {
		t.Run(input, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "untrusted-fifo")
			if err := syscall.Mkfifo(path, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, executable, "-test.run=^TestRecoveryInputsRejectFIFOWithoutWriter$", "-test.count=1")
			command.Env = append(os.Environ(), "NOC_RECOVERY_FIFO_CASE="+input, "NOC_RECOVERY_FIFO_PATH="+path)
			output, err := command.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal("protected recovery input blocked waiting for a FIFO writer")
			}
			if err != nil {
				t.Fatalf("FIFO rejection failed: %v: %s", err, output)
			}
		})
	}
}
