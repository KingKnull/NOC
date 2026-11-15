package sentinel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"noc.local/platform/internal/logcollector"
)

const pressureRoot = "/pressure"

// This opt-in kernel/process lab refuses a host filesystem. All lab writes use
// a runner-owned bounded tmpfs; it proves neither media durability nor
// enrollment, server receipts or collection during rejected admission.
func TestNativeQueueStoragePressure(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires scripts/run-sentinel-storage-pressure.py isolated Docker tmpfs")
	}
	checkPressureMount(t)
	if kind := os.Getenv("ATLAS_PRESSURE_CHILD"); kind != "" {
		pressureChild(t, kind, os.Getenv("ATLAS_PRESSURE_MODE"), os.Getenv("ATLAS_PRESSURE_ACTION"))
		return
	}
	for _, kind := range []string{"metric", "log", "software"} {
		for _, mode := range []string{"bytes", "inodes"} {
			t.Run(kind+"_"+mode, func(t *testing.T) {
				caseDir := filepath.Join(pressureRoot, kind+"-"+mode)
				if err := os.Mkdir(caseDir, 0700); err != nil {
					t.Fatal(err)
				}
				// The entire case directory was created exclusively by this test.
				t.Cleanup(func() { os.RemoveAll(caseDir) })
				child, input, output := startPressureChild(t, kind, mode, "fail")
				before := readPressureMessage(t, output)
				if before.Phase != "ready" || len(before.Files) < 2 {
					t.Fatal("writer did not durably seed backlog", before)
				}
				filled := fillPressureMount(t, caseDir, mode)
				if _, err := fmt.Fprintln(input, "fail"); err != nil {
					t.Fatal(err)
				}
				failed := readPressureMessage(t, output)
				if failed.Phase != "failed" || !reflect.DeepEqual(before.Files, failed.Files) || before.PendingSHA256 != failed.PendingSHA256 || before.Producer != failed.Producer {
					t.Fatal("pressure damaged admitted original/checkpoint or left unpublished staging", failed)
				}
				if err := child.Process.Kill(); err != nil {
					t.Fatal(err)
				}
				waitErr := child.Wait()
				status, ok := child.ProcessState.Sys().(syscall.WaitStatus)
				if waitErr == nil || !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
					t.Fatal("writer was not killed and reaped", waitErr)
				}
				input.Close()
				releasePressure(t, filled)
				restarted, _, restartedOutput := startPressureChild(t, kind, mode, "recover")
				recovered := readPressureMessage(t, restartedOutput)
				if recovered.Phase != "recovered" || !reflect.DeepEqual(before.Files, recovered.Files) || recovered.PendingSHA256 != before.PendingSHA256 || recovered.Producer != before.Producer {
					t.Fatal("new process reset or changed backlog identity/keys/checkpoints", recovered)
				}
				if kind == "metric" {
					want := "0"
					if mode == "bytes" {
						want = "1"
					}
					if failed.Accounting == nil || failed.Accounting.Validate() != nil || !failed.Accounting.Uncertain || failed.Accounting.RejectedSamplesLowerBound != want || recovered.Accounting == nil || recovered.Accounting.Validate() != nil || recovered.Accounting.RejectedSamplesLowerBound != want || !recovered.Accounting.Uncertain || recovered.Accounting.UncleanRestarts != "1" || !recovered.Accounting.Since.Equal(before.Accounting.Since) {
						t.Fatal("kernel pressure/reaped restart erased durable refusals or uncertainty", failed.Accounting, recovered.Accounting)
					}
				}
				if kind == "software" {
					want := "0"
					if mode == "bytes" {
						want = "1"
					}
					a, b := failed.TypedAccounting, recovered.TypedAccounting
					if a == nil || b == nil || a.Validate() != nil || b.Validate() != nil || !a.Uncertain || !b.Uncertain || a.RejectedSoftwareSnapshotsLowerBound != want || b.RejectedSoftwareSnapshotsLowerBound != want || a.RejectedFileIntegritySnapshotsLowerBound != "0" || b.UncleanRestarts != "1" || !b.Since.Equal(before.TypedAccounting.Since) {
						t.Fatal("typed pressure lost refusal/gap accounting", a, b)
					}
				}
				if kind == "log" {
					want := "0"
					if mode == "bytes" {
						want = "1"
					}
					a, b := failed.LogAccounting, recovered.LogAccounting
					if a == nil || b == nil || a.Validate() != nil || b.Validate() != nil || !a.Uncertain || !b.Uncertain || a.AdmissionBlocksLowerBound != want || b.AdmissionBlocksLowerBound != want || b.UncleanRestarts != "1" || !b.Since.Equal(before.LogAccounting.Since) {
						t.Fatal("log kernel pressure erased accounting", a, b)
					}
				}
				drained := readPressureMessage(t, restartedOutput)
				if drained.Phase != "drained" || drained.NextSequence != "2" {
					t.Fatal("local matching receipt or next sequence failed", drained)
				}
				if err := restarted.Wait(); err != nil {
					t.Fatal("restarted writer did not exit cleanly", err)
				}
				t.Logf("kernel=%s admitted=1 rejected_new=1 checkpoint_or_write_ENOSPC=true killed=SIGKILL reaped=true restart_exit=0 exact_original_key_producer_checkpoint=true local_fixture_ack=true next_sequence=2", mode)
			})
		}
	}
}

func checkPressureMount(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("pressure lab must run as an unprivileged container user")
	}
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	valid := false
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 6 && fields[4] == pressureRoot && strings.Contains(line, " - tmpfs tmpfs ") && strings.Contains(line, "size=32768k") && strings.Contains(line, "nr_inodes=512") {
			valid = true
		}
	}
	var fs syscall.Statfs_t
	if !valid || syscall.Statfs(pressureRoot, &fs) != nil || fs.Type != 0x01021994 || fs.Blocks*uint64(fs.Bsize) != 32<<20 || fs.Files != 512 {
		t.Fatal("refusing anything except explicitly bounded32MiB/512-inode /pressure tmpfs")
	}
}

type pressureMessage struct {
	Phase           string                   `json:"phase"`
	Files           map[string]string        `json:"files,omitempty"`
	PendingSHA256   string                   `json:"pending_sha256,omitempty"`
	Producer        string                   `json:"producer,omitempty"`
	NextSequence    string                   `json:"next_sequence,omitempty"`
	Accounting      *CapacityAccounting      `json:"capacity_accounting,omitempty"`
	TypedAccounting *TypedCapacityAccounting `json:"typed_capacity_accounting,omitempty"`
	LogAccounting   *logcollector.Accounting `json:"log_accounting,omitempty"`
}

func pressureFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.Name() == "instance.lock" || e.Name() == ".collector.lock" {
			continue
		}
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".state-") || strings.HasPrefix(e.Name(), ".publish-") {
			t.Fatal("unexpected/retained staging", e.Name())
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = PayloadSHA256(raw)
	}
	return files
}

func emitPressure(t *testing.T, m pressureMessage) {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("PRESSURE " + string(raw))
}

func startPressureChild(t *testing.T, kind, mode, action string) (*exec.Cmd, *os.File, *bufio.Scanner) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestNativeQueueStoragePressure$", "-test.v", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "ATLAS_PRESSURE_CHILD="+kind, "ATLAS_PRESSURE_MODE="+mode, "ATLAS_PRESSURE_ACTION="+action)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdin = read
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	read.Close()
	t.Cleanup(func() {
		write.Close()
		out.Close()
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	return cmd, write, bufio.NewScanner(out)
}

func readPressureMessage(t *testing.T, s *bufio.Scanner) pressureMessage {
	t.Helper()
	for s.Scan() {
		line := s.Text()
		if !strings.HasPrefix(line, "PRESSURE ") {
			t.Log(line)
			continue
		}
		// Retain only digests and non-secret provenance in the lab evidence.
		t.Log(line)
		var m pressureMessage
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "PRESSURE ")), &m) != nil {
			t.Fatal("invalid child evidence")
		}
		return m
	}
	t.Fatal("child closed before evidence", s.Err())
	return pressureMessage{}
}

func fillPressureMount(t *testing.T, dir, mode string) []string {
	t.Helper()
	paths := []string{}
	// Even assertion failure frees only our pressure files before other cases.
	t.Cleanup(func() {
		for _, path := range paths {
			os.Remove(path)
		}
	})
	if mode == "bytes" {
		path := filepath.Join(dir, "pressure-bytes")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
		chunk := make([]byte, 4096)
		for {
			_, err = f.Write(chunk)
			if err != nil {
				break
			}
		}
		f.Close()
		if !errors.Is(err, syscall.ENOSPC) {
			t.Fatal("not real kernel byte ENOSPC", err)
		}
	} else if mode == "inodes" {
		for i := 0; i < 1024; i++ {
			path := filepath.Join(dir, fmt.Sprintf("pressure-inode-%04d", i))
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if errors.Is(err, syscall.ENOSPC) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
			paths = append(paths, path)
		}
	} else {
		t.Fatal("invalid pressure mode")
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(pressureRoot, &fs); err != nil {
		t.Fatal(err)
	}
	if mode == "bytes" && (fs.Bavail != 0 || fs.Ffree == 0) || mode == "inodes" && (fs.Ffree != 0 || fs.Bavail == 0) {
		t.Fatal("pressure did not exhaust the intended kernel resource", fs)
	}
	t.Logf("actual kernel resource: Bavail=%d Ffree=%d pressure_files=%d", fs.Bavail, fs.Ffree, len(paths))
	return paths
}

func releasePressure(t *testing.T, paths []string) {
	t.Helper()
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(pressureRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Sync(); err != nil {
		t.Fatal(err)
	}
}

func pressureChild(t *testing.T, kind, mode, action string) {
	t.Helper()
	if kind != "metric" && kind != "software" && kind != "log" || mode != "bytes" && mode != "inodes" || action != "fail" && action != "recover" {
		t.Fatal("invalid child mode")
	}
	dir := filepath.Join(pressureRoot, kind+"-"+mode, "queue")
	cfg := QueueConfig{Directory: dir, MaxBytes: 16 << 20, MaxEvents: 100, ReserveBytes: 0}
	var metric *Outbox
	var record *RecordOutbox
	var logs *logcollector.Store
	var err error
	position := logcollector.Position{InputID: "pressure-log", Generation: testAsset, Kind: "file", Path: "/explicit-lab-source", Offset: 0}
	if kind == "metric" {
		metric, err = OpenOutbox(cfg, testAgent, testFingerprint)
		if err == nil {
			defer metric.Close()
		}
	} else if kind == "software" {
		record, err = OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if err == nil {
			defer record.Close()
		}
	} else {
		logs, err = logcollector.Open(logcollector.Options{Directory: dir, SourceID: testSource, MaxBytes: cfg.MaxBytes, MaxEvents: 100, Sentinel: &logcollector.SentinelProvenance{AgentID: testAgent, CertificateSHA256: testFingerprint, ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64)}})
		if err == nil {
			defer logs.Close()
		}
	}
	if err != nil {
		t.Fatal("queue open", err)
	}
	rawLog := []byte("identical occurrence\x00\xff\n")
	enqueue := func() (string, error) {
		if metric != nil {
			r, e := metric.Enqueue(context.Background(), validLocalSample())
			return r.Sample.Sequence, e
		}
		if record != nil {
			r, e := record.Enqueue(context.Background(), recordLocalObservation())
			return r.Sequence, e
		}
		start := position.Offset
		position.Offset += int64(len(rawLog))
		r, e := logs.Enqueue(context.Background(), rawLog, position, start, false, "", "live_recovery")
		return fmt.Sprint(r.EndOffset / int64(len(rawLog))), e
	}
	if action == "fail" {
		if logs != nil {
			if err = logs.Begin(position, false); err != nil {
				t.Fatal(err)
			}
		}
		if seq, e := enqueue(); e != nil || seq != "1" {
			t.Fatal("seed admission", seq, e)
		}
	}
	message := pressureMessage{Files: pressureFiles(t, dir)}
	var sample *PendingSample
	var typed *PendingRecord
	var event logcollector.Event
	if metric != nil {
		sample, err = metric.Next()
		if err != nil || sample == nil {
			t.Fatal("metric original", err)
		}
		message.Producer, message.PendingSHA256 = metric.ProducerID(), sample.SHA256
		message.Accounting = metric.Stats().CapacityAccounting
	} else if record != nil {
		typed, err = record.Peek()
		if err != nil || typed == nil {
			t.Fatal("typed original", err)
		}
		message.Producer, message.PendingSHA256 = typed.Request.ProducerID, typed.SHA256
		message.TypedAccounting = record.Stats().TypedCapacityAccounting
	} else {
		pending, e := logs.Pending(2)
		if e != nil || len(pending) != 1 {
			t.Fatal("log original", e)
		}
		event = pending[0]
		original, decodeErr := base64.StdEncoding.DecodeString(event.RawBase64)
		if decodeErr != nil || !bytes.Equal(original, rawLog) {
			t.Fatal("log bytes changed", decodeErr)
		}
		position = event.Checkpoint
		message.Producer = event.Generation
		canonical, e := json.Marshal(event)
		if e != nil {
			t.Fatal(e)
		}
		message.PendingSHA256 = PayloadSHA256(canonical)
		message.LogAccounting = logs.Stats().Accounting
	}
	if action == "fail" {
		message.Phase = "ready"
		emitPressure(t, message)
		input := bufio.NewScanner(os.Stdin)
		if !input.Scan() || input.Text() != "fail" {
			t.Fatal("missing pressure barrier")
		}
		_, e := enqueue()
		if mode == "bytes" {
			if !errors.Is(e, ErrQueueCapacity) && !errors.Is(e, logcollector.ErrCapacity) {
				t.Fatal("byte preflight not rejected", e)
			}
			if metric != nil {
				err = metric.persistState(true)
				metric.poison(err)
			} else if record != nil {
				err = record.Ack(recordAccepted(typed))
			} else {
				// ACK of an already saved cursor needs no new checkpoint inode.
				// Exercise actual changed metadata while retaining the original.
				generation, e := logcollector.NewID()
				if e != nil {
					t.Fatal(e)
				}
				next := event.Checkpoint
				next.Generation, next.Offset = generation, 0
				next.AnchorBytes, next.AnchorSHA256 = 0, ""
				err = logs.Begin(next, false)
			}
			if !errors.Is(err, syscall.ENOSPC) {
				t.Fatal("checkpoint did not get kernel byte ENOSPC", err)
			}
		} else if !errors.Is(e, syscall.ENOSPC) {
			t.Fatal("enqueue did not get kernel inode ENOSPC", e)
		}
		if metric != nil && metric.Stats().State != "integrity_failure" || record != nil && record.Stats().State != "uncertain" {
			t.Fatal("failed native queue did not fail closed")
		}
		message.Phase, message.Files = "failed", pressureFiles(t, dir)
		if metric != nil {
			message.Accounting = metric.Stats().CapacityAccounting
		}
		if record != nil {
			message.TypedAccounting = record.Stats().TypedCapacityAccounting
		}
		if logs != nil {
			message.LogAccounting = logs.Stats().Accounting
			if logs.Stats().State != "integrity_failure" {
				t.Fatal("failed log queue allowed delivery")
			}
		}
		emitPressure(t, message)
		// Remain alive holding the real writer lock until parent SIGKILL/reap.
		input.Scan()
		t.Fatal("writer terminated without required SIGKILL")
	}
	message.Phase = "recovered"
	emitPressure(t, message)
	if metric != nil {
		if err = metric.Acknowledge(sample, acceptedReceipt(sample)); err != nil {
			t.Fatal(err)
		}
		if p, e := metric.Next(); e != nil || p != nil {
			t.Fatal("metric did not drain", e)
		}
	} else if record != nil {
		receipt := recordAccepted(typed)
		if err = record.Ack(receipt); err != nil {
			t.Fatal(err)
		}
		if err = record.Ack(receipt); err != nil {
			t.Fatal("matching receipt not idempotent", err)
		}
		if p, e := record.Peek(); e != nil || p != nil {
			t.Fatal("record did not drain", e)
		}
	} else {
		if err = logs.Acknowledge(event.EventID); err != nil {
			t.Fatal(err)
		}
		if pending, e := logs.Pending(2); e != nil || len(pending) != 0 {
			t.Fatal("logs did not drain", e)
		}
	}
	seq, e := enqueue()
	if e != nil || seq != "2" {
		t.Fatal("new sequence reset after restart/ACK", seq, e)
	}
	emitPressure(t, pressureMessage{Phase: "drained", NextSequence: seq})
}

// Publication failures remain outside the cleanup boundary. The attempted
// fully fsynced staging and pre-existing destination must both survive.
func TestAtomicPrivateWritePreservesPublicationConflict(t *testing.T) {
	dir, err := privateDirectory(filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err = atomicPrivateWrite(dir, "original", []byte("prior original"), false); err != nil {
		t.Fatal(err)
	}
	if err = atomicPrivateWrite(dir, "original", []byte("conflicting attempt"), false); !errors.Is(err, syscall.EEXIST) {
		t.Fatal("exclusive publication not rejected", err)
	}
	raw, err := readPrivateAt(dir, "original", 1024)
	if err != nil || string(raw) != "prior original" {
		t.Fatal("prior original changed", err)
	}
	entries, err := dir.ReadDir(-1)
	if err != nil {
		t.Fatal(err)
	}
	staging := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".state-") {
			staging++
			raw, err := readPrivateAt(dir, entry.Name(), 1024)
			if err != nil || string(raw) != "conflicting attempt" {
				t.Fatal("ambiguous staging changed", err)
			}
		}
	}
	if staging != 1 {
		t.Fatal("publication ambiguity was deleted", staging)
	}
}
