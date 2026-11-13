package recovery

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type storageRunner func(context.Context, string, bool, *os.File, io.Writer, StorageKey) error

type statusCapture struct {
	data     bytes.Buffer
	exceeded bool
}

func (w *statusCapture) Write(p []byte) (int, error) {
	// Continue draining even on overflow so a child never blocks on a full pipe.
	if !w.exceeded {
		if w.data.Len()+len(p) > 512<<10 {
			w.exceeded = true
		} else {
			w.data.Write(p)
		}
	}
	return len(p), nil
}

func checkGPGStatus(raw []byte, decrypt bool) error {
	begin, end, info, good, okay := false, false, false, false, false
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "[GNUPG:]" {
			return fmt.Errorf("invalid GnuPG status protocol")
		}
		switch fields[1] {
		case "BEGIN_ENCRYPTION":
			if decrypt || begin || len(fields) != 4 || fields[2] != "2" || fields[3] != "9" {
				return fmt.Errorf("AES256/integrity-protected encryption status required")
			}
			begin = true
		case "END_ENCRYPTION":
			if decrypt || end {
				return fmt.Errorf("unexpected encryption completion")
			}
			end = true
		case "DECRYPTION_INFO":
			if !decrypt || info || (len(fields) != 4 && len(fields) != 5) || fields[2] != "2" || fields[3] != "9" || (len(fields) == 5 && fields[4] != "0") {
				return fmt.Errorf("AES256/MDC decryption status required")
			}
			info = true
		case "GOODMDC":
			if !decrypt || good {
				return fmt.Errorf("unexpected integrity status")
			}
			good = true
		case "DECRYPTION_OKAY":
			if !decrypt || okay {
				return fmt.Errorf("unexpected decryption completion")
			}
			okay = true
		case "BADMDC", "ERRMDC", "DECRYPTION_FAILED", "ERROR", "FAILURE", "NODATA", "UNEXPECTED", "NO_SECKEY", "ENC_TO", "GOODSIG", "BADSIG":
			return fmt.Errorf("GnuPG rejected the required symmetric/integrity-protected operation")
		}
	}
	if decrypt {
		if !info || !good || !okay {
			return fmt.Errorf("complete authenticated GnuPG decryption required")
		}
	} else if !begin || !end {
		return fmt.Errorf("complete GnuPG encryption required")
	}
	return nil
}

func runGPG(ctx context.Context, bin string, decrypt bool, in *os.File, out io.Writer, key StorageKey) error {
	if err := key.authenticated(); err != nil {
		return err
	}
	home, err := os.MkdirTemp("", "noc-backup-gpg-")
	if err != nil {
		return err
	}
	defer func() {
		// Only the agent for this newly reserved private home is stopped. Never use
		// the operator's ordinary keyring, agent or configuration.
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		stop := exec.CommandContext(cleanup, pgTool(bin, "gpgconf"), "--homedir", home, "--kill", "gpg-agent")
		stop.Stdout = io.Discard
		stop.Stderr = io.Discard
		_ = stop.Run()
		_ = os.RemoveAll(home)
	}()
	pass, err := os.OpenFile(filepath.Join(home, "passphrase"), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer pass.Close()
	if _, err = pass.Write(key.passphrase); err != nil {
		return err
	}
	if _, err = pass.Seek(0, 0); err != nil {
		return err
	}
	statusRead, statusWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	defer statusRead.Close()
	defer statusWrite.Close()
	args := []string{"--no-options", "--homedir", home, "--batch", "--no-tty", "--pinentry-mode", "loopback", "--no-symkey-cache", "--no-auto-key-retrieve", "--auto-key-locate", "clear", "--passphrase-fd", "3", "--status-fd", "4", "--output", "-"}
	if decrypt {
		args = append(args, "--decrypt")
	} else {
		args = append(args, "--cipher-algo", "AES256", "--force-mdc", "--compress-algo", "none", "--s2k-mode", "3", "--s2k-digest-algo", "SHA256", "--s2k-count", "65011712", "--symmetric")
	}
	command := exec.CommandContext(ctx, pgTool(bin, "gpg"), args...)
	command.WaitDelay = 2 * time.Second
	command.Stdin = in
	command.Stdout = out
	command.Stderr = io.Discard
	command.ExtraFiles = []*os.File{pass, statusWrite}
	statuses := &statusCapture{}
	statusDone := make(chan error, 1)
	go func() { _, err := io.Copy(statuses, statusRead); statusDone <- err }()
	operationErr := command.Run()
	statusWrite.Close()
	// A descendant must not keep this operation waiting through an inherited FD.
	_ = statusRead.SetReadDeadline(time.Now().Add(2 * time.Second))
	statusErr := <-statusDone
	if operationErr != nil {
		return fmt.Errorf("local GnuPG operation failed; inspect protected tool/agent configuration")
	}
	if statusErr != nil || statuses.exceeded {
		return fmt.Errorf("GnuPG status protocol exceeded its bound")
	}
	return checkGPGStatus(statuses.data.Bytes(), decrypt)
}
