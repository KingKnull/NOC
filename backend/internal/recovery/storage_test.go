package recovery

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
)

func storageFixture(t *testing.T) (VerifiedBackup, StorageKey, StorageOptions, string, []byte, ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	root := t.TempDir()
	keyPath := filepath.Join(root, "key")
	if _, err := GenerateStorageKey(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := ReadStorageKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	data := append([]byte("PGDMP"), bytes.Repeat([]byte("sensitive-fixture-body\n"), 100000)...)
	source := backupFixture()
	source.ArchiveSHA256 = evidence.Hash(data)
	source.ArchiveSize = int64(len(data))
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw, err := SealBackup(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	backup, err := VerifyBackup(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "database.dump")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	// This parser stub is for the file-publication pipeline only. The fixture is
	// not a valid PostgreSQL archive and this does not qualify pg_restore.
	toolBin := filepath.Join(root, "pg-bin")
	os.Mkdir(toolBin, 0700)
	os.WriteFile(filepath.Join(toolBin, "pg_restore"), []byte("#!/bin/sh\nexit 0\n"), 0700)
	return backup, key, StorageOptions{Directory: filepath.Join(root, "encrypted"), PGBin: toolBin, Reason: "Unit storage-publication fixture"}, path, data, pub, priv
}

// fakeStorage is a reversible transport fixture, never a cryptographic engine.
func fakeStorage(ctx context.Context, _ string, decrypt bool, in *os.File, out io.Writer, key StorageKey) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	prefix := []byte("NOC_TEST_ONLY_CIPHER:" + key.ID() + "\n")
	if decrypt {
		if !bytes.HasPrefix(raw, prefix) {
			return fmt.Errorf("fake transport key mismatch")
		}
		raw = raw[len(prefix):]
	} else {
		raw = append(prefix, raw...)
	}
	_, err = out.Write(raw)
	return err
}

func TestStorageKeyPrivateFileCustodyAndIndependentRecoveryCopy(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "key")
	id, err := GenerateStorageKey(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) != 65 {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("storage key not private")
	}
	second := filepath.Join(root, "recovery-key")
	if err = os.WriteFile(second, raw, 0600); err != nil {
		t.Fatal(err)
	}
	os.Remove(path)
	restored, err := ReadStorageKey(second)
	if err != nil || restored.ID() != id {
		t.Fatal("independent key copy failed", err)
	}
	if _, err = GenerateStorageKey(second); err == nil {
		t.Fatal("existing recovery key overwritten")
	}
	after, _ := os.ReadFile(second)
	if !bytes.Equal(after, raw) {
		t.Fatal("existing key changed")
	}
	os.Chmod(second, 0640)
	if _, err = ReadStorageKey(second); err == nil {
		t.Fatal("group-readable key accepted")
	}
	os.Chmod(second, 0600)
	link := filepath.Join(root, "link")
	os.Symlink(second, link)
	if _, err = ReadStorageKey(link); err == nil {
		t.Fatal("symlink key accepted")
	}
	invalid := filepath.Join(root, "invalid")
	os.WriteFile(invalid, []byte(strings.Repeat("z", 64)), 0600)
	if _, err = ReadStorageKey(invalid); err == nil {
		t.Fatal("non-hex key accepted")
	}
	if err = (StorageKey{}).authenticated(); err == nil {
		t.Fatal("fabricated key accepted")
	}
}

func TestStorageSignedManifestDomainClockAndPrivateProvenance(t *testing.T) {
	backup, key, options, path, _, pub, priv := storageFixture(t)
	source, err := protectBackup(context.Background(), path, backup, key, options, fakeStorage)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := SealStorage(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyStorage(sealed, pub, evidence.Hash(sealed), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyBackup(sealed, pub, evidence.Hash(sealed), time.Now()); err == nil {
		t.Fatal("storage proof replayed as backup")
	}
	if _, err = VerifyStorage(sealed, pub, strings.Repeat("0", 64), time.Now()); err == nil {
		t.Fatal("wrong storage digest accepted")
	}
	v.Payload.ArchiveSize++
	if _, err = v.Authenticated(); err == nil {
		t.Fatal("modified storage proof accepted")
	}
	if _, err = (VerifiedStorage{Payload: source, SHA256: evidence.Hash(sealed)}).Authenticated(); err == nil {
		t.Fatal("fabricated storage proof accepted")
	}
	duplicate := append([]byte(`{"schema_version":1,`), sealed[1:]...)
	if _, err = VerifyStorage(duplicate, pub, evidence.Hash(duplicate), time.Now()); err == nil {
		t.Fatal("ambiguous storage proof accepted")
	}
	source.ProtectedAt = time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	if _, err = SealStorage(source, priv, time.Now()); err == nil {
		t.Fatal("future storage source sealed")
	}
	late, _ := seal("noc.encrypted-backup-manifest", source, priv, time.Now().Add(-time.Hour))
	if _, err = VerifyStorage(late, pub, evidence.Hash(late), time.Now().Add(2*time.Hour)); err == nil {
		t.Fatal("storage clock unbound from signature")
	}
}

func TestStorageProtectRoundTripPublicationAndCipherManifestBinding(t *testing.T) {
	backup, key, options, path, data, pub, priv := storageFixture(t)
	source, err := protectBackup(context.Background(), path, backup, key, options, fakeStorage)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(options.Directory)
	if info.Mode().Perm() != 0700 {
		t.Fatal("encrypted directory not private")
	}
	for _, name := range []string{"database.dump.gpg", "backup-manifest.json", "storage-source.json"} {
		info, err := os.Stat(filepath.Join(options.Directory, name))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(name, err)
		}
	}
	if _, err = os.Stat(filepath.Join(options.Directory, "database.dump")); !os.IsNotExist(err) {
		t.Fatal("plaintext archive published in encrypted bundle")
	}
	sealed, err := SealStorage(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyStorage(sealed, pub, evidence.Hash(sealed), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	recovered := options
	recovered.Directory = filepath.Join(t.TempDir(), "recovered")
	if err = decryptBackup(context.Background(), options.Directory, verified, backup, key, recovered, fakeStorage); err != nil {
		t.Fatal(err)
	}
	plain, err := os.ReadFile(filepath.Join(recovered.Directory, "database.dump"))
	if err != nil || !bytes.Equal(plain, data) {
		t.Fatal("exact archive not recovered", err)
	}
	original, _ := backup.AuthenticatedManifest()
	copyRaw, _ := os.ReadFile(filepath.Join(recovered.Directory, "backup-manifest.json"))
	if !bytes.Equal(original, copyRaw) {
		t.Fatal("original signed backup bytes changed")
	}
	copied, err := evidence.Read(filepath.Join(recovered.Directory, "backup-source.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed BackupSource
	if err = evidence.Strict(copied, &parsed); err != nil || parsed.Validate() != nil {
		t.Fatal("invalid recovered source", err)
	}
	if entries, _ := filepath.Glob(filepath.Join(recovered.Directory, ".noc-recovered-*")); len(entries) != 0 {
		t.Fatal("successful recovery left staged plaintext")
	}
	before, _ := os.ReadFile(filepath.Join(options.Directory, "database.dump.gpg"))
	if _, err = protectBackup(context.Background(), path, backup, key, options, fakeStorage); err == nil {
		t.Fatal("existing encrypted bundle overwritten")
	}
	after, _ := os.ReadFile(filepath.Join(options.Directory, "database.dump.gpg"))
	if !bytes.Equal(before, after) {
		t.Fatal("existing encrypted archive changed")
	}
	if err = decryptBackup(context.Background(), options.Directory, verified, backup, key, recovered, fakeStorage); err == nil {
		t.Fatal("existing plaintext directory overwritten")
	}
}

func TestStorageLateEncryptionRecoveryAndPublicationFailuresCleanPartialFiles(t *testing.T) {
	for _, phase := range []string{"encrypt", "integrity", "wrong plaintext", "oversized plaintext"} {
		t.Run(phase, func(t *testing.T) {
			backup, key, options, path, _, _, _ := storageFixture(t)
			run := func(ctx context.Context, bin string, decrypt bool, in *os.File, out io.Writer, key StorageKey) error {
				if phase == "encrypt" && !decrypt {
					out.Write([]byte("partial encrypted file"))
					return fmt.Errorf("tool unavailable")
				}
				if decrypt && phase == "integrity" {
					fakeStorage(ctx, bin, decrypt, in, out, key)
					return fmt.Errorf("late MDC rejection")
				}
				if decrypt && phase == "wrong plaintext" {
					_, err := out.Write([]byte("PGDMPdifferent"))
					return err
				}
				if decrypt && phase == "oversized plaintext" {
					if err := fakeStorage(ctx, bin, decrypt, in, out, key); err != nil {
						return err
					}
					_, err := out.Write([]byte("extra"))
					return err
				}
				return fakeStorage(ctx, bin, decrypt, in, out, key)
			}
			if _, err := protectBackup(context.Background(), path, backup, key, options, run); err == nil {
				t.Fatal("failed protection published success")
			}
			if _, err := os.Stat(options.Directory); !os.IsNotExist(err) {
				t.Fatal("failed protection left bundle/completion files")
			}
		})
	}
}

func TestStorageDecryptRejectsTamperWrongKeyAndLateIntegrityWithoutPublication(t *testing.T) {
	backup, key, options, path, _, pub, priv := storageFixture(t)
	source, err := protectBackup(context.Background(), path, backup, key, options, fakeStorage)
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := SealStorage(source, priv, time.Now())
	storage, err := VerifyStorage(sealed, pub, evidence.Hash(sealed), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cipherPath := filepath.Join(options.Directory, "database.dump.gpg")
	cipher, _ := os.ReadFile(cipherPath)
	attempt := func(k StorageKey, run storageRunner) error {
		recovery := options
		recovery.Directory = filepath.Join(t.TempDir(), "recover")
		err := decryptBackup(context.Background(), options.Directory, storage, backup, k, recovery, run)
		if err != nil {
			if _, e := os.Stat(recovery.Directory); !os.IsNotExist(e) {
				t.Fatal("failed decryption published a recovery directory")
			}
		}
		return err
	}
	changed := append([]byte{}, cipher...)
	changed[len(changed)-1] ^= 1
	os.WriteFile(cipherPath, changed, 0600)
	called := false
	run := func(ctx context.Context, bin string, decrypt bool, in *os.File, out io.Writer, key StorageKey) error {
		called = true
		return fakeStorage(ctx, bin, decrypt, in, out, key)
	}
	if err = attempt(key, run); err == nil || called {
		t.Fatal("cipher tamper reached decryptor", err)
	}
	os.WriteFile(cipherPath, cipher, 0600)
	wrongPath := filepath.Join(t.TempDir(), "wrong")
	GenerateStorageKey(wrongPath)
	wrong, _ := ReadStorageKey(wrongPath)
	if err = attempt(wrong, run); err == nil || called {
		t.Fatal("wrong key reached decryptor", err)
	}
	late := func(ctx context.Context, bin string, decrypt bool, in *os.File, out io.Writer, key StorageKey) error {
		if err := fakeStorage(ctx, bin, decrypt, in, out, key); err != nil {
			return err
		}
		return fmt.Errorf("late integrity rejection after plaintext")
	}
	if err = attempt(key, late); err == nil {
		t.Fatal("late integrity failure published plaintext")
	}
}

func TestStorageCompleteBindingAndBounds(t *testing.T) {
	backup, key, options, path, _, _, _ := storageFixture(t)
	source, err := protectBackup(context.Background(), path, backup, key, options, fakeStorage)
	if err != nil {
		t.Fatal(err)
	}
	edits := map[string]func(*StorageSource){"installation": func(s *StorageSource) { s.InstallationID = "50000000-0000-4000-8000-000000000001" }, "backup": func(s *StorageSource) { s.BackupID = "50000000-0000-4000-8000-000000000001" }, "manifest": func(s *StorageSource) { s.BackupManifestSHA256 = strings.Repeat("0", 64) }, "key": func(s *StorageSource) { s.StorageKeyID = strings.Repeat("0", 64) }, "archive": func(s *StorageSource) { s.ArchiveSHA256 = strings.Repeat("0", 64) }, "archive size": func(s *StorageSource) { s.ArchiveSize-- }, "cipher budget": func(s *StorageSource) { s.CiphertextSize = MaxCipherBytes + 1 }, "encryption": func(s *StorageSource) { s.Encryption = "unknown" }, "clock": func(s *StorageSource) { s.ProtectedAt = "2000-01-01T00:00:00Z" }}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			s := source
			edit(&s)
			if _, err := bindStorage(s, backup, key); err == nil {
				t.Fatal("invalid source binding accepted")
			}
		})
	}
	var out StorageSource
	raw, _ := json.Marshal(source)
	raw = append([]byte(`{"unknown":true,`), raw[1:]...)
	if err = evidence.Strict(raw, &out); err == nil {
		t.Fatal("unknown storage source fields accepted")
	}
}

func TestStorageGPGStatusRequiresAES256IntegrityAndCompleteOperations(t *testing.T) {
	encrypted := []byte("[GNUPG:] BEGIN_ENCRYPTION 2 9\n[GNUPG:] END_ENCRYPTION\n")
	decrypted := []byte("[GNUPG:] DECRYPTION_INFO 2 9 0\n[GNUPG:] DECRYPTION_OKAY\n[GNUPG:] GOODMDC\n")
	if err := checkGPGStatus(encrypted, false); err != nil {
		t.Fatal(err)
	}
	if err := checkGPGStatus(decrypted, true); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", "[GNUPG:] DECRYPTION_OKAY\n", "[GNUPG:] DECRYPTION_INFO 0 9 0\n[GNUPG:] DECRYPTION_OKAY\n[GNUPG:] GOODMDC\n", "[GNUPG:] DECRYPTION_INFO 2 7 0\n[GNUPG:] DECRYPTION_OKAY\n[GNUPG:] GOODMDC\n", string(decrypted) + "[GNUPG:] BADMDC\n", string(decrypted) + "[GNUPG:] ENC_TO key\n", string(decrypted) + string(decrypted), "bad status\n"} {
		if err := checkGPGStatus([]byte(raw), true); err == nil {
			t.Fatal("invalid decrypt status accepted", raw)
		}
	}
	if err := checkGPGStatus([]byte("[GNUPG:] BEGIN_ENCRYPTION 0 9\n[GNUPG:] END_ENCRYPTION\n"), false); err == nil {
		t.Fatal("unprotected encryption accepted")
	}
	status := &statusCapture{}
	status.Write(bytes.Repeat([]byte("x"), 512<<10))
	status.Write([]byte("overflow"))
	if !status.exceeded || status.data.Len() != 512<<10 {
		t.Fatal("status protocol unbounded")
	}
}

func TestStorageGPGProcessUsesPrivateDescriptorsAndOwnedHome(t *testing.T) {
	root := t.TempDir()
	keyPath := filepath.Join(root, "key")
	GenerateStorageKey(keyPath)
	key, err := ReadStorageKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "home-path")
	script := "#!/bin/sh\nprev=''\nhome=''\nfor value in \"$@\"; do\n [ \"$prev\" = --homedir ] && home=\"$value\"\n prev=\"$value\"\ndone\nprintf '%s' \"$home\" > '" + marker + "'\nIFS= read -r secret <&3\n[ \"${#secret}\" = 64 ] || exit 8\n[ -d \"$home\" ] || exit 9\nprintf '[GNUPG:] BEGIN_ENCRYPTION 2 9\\n[GNUPG:] END_ENCRYPTION\\n' >&4\ncat\n"
	os.WriteFile(filepath.Join(root, "gpg"), []byte(script), 0700)
	os.WriteFile(filepath.Join(root, "gpgconf"), []byte("#!/bin/sh\nexit 0\n"), 0700)
	input := filepath.Join(root, "input")
	os.WriteFile(input, []byte("process fixture"), 0600)
	in, _ := os.Open(input)
	defer in.Close()
	var out bytes.Buffer
	if err = runGPG(context.Background(), root, false, in, &out, key); err != nil {
		t.Fatal(err)
	}
	if out.String() != "process fixture" {
		t.Fatal("process stream changed")
	}
	home, _ := os.ReadFile(marker)
	if _, err = os.Stat(string(home)); !os.IsNotExist(err) {
		t.Fatal("private keyring/passphrase home not cleaned")
	}
	if bytes.Contains(out.Bytes(), key.passphrase) {
		t.Fatal("storage key exposed in stdout")
	}
}

func TestStorageLiveGnuPGIndependentKeyRecoveryAndIntegrity(t *testing.T) {
	if os.Getenv("NOC_TEST_GPG") != "1" {
		t.Skip("NOC_TEST_GPG not enabled; real GnuPG agent encryption/decryption remains unverified")
	}
	root := t.TempDir()
	path := filepath.Join(root, "key")
	GenerateStorageKey(path)
	key, err := ReadStorageKey(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	recoveryPath := filepath.Join(root, "independent-recovery-key")
	os.WriteFile(recoveryPath, raw, 0600)
	os.Remove(path)
	inputPath := filepath.Join(root, "input")
	original := bytes.Repeat([]byte("independent offline recovery fixture\n"), 10000)
	os.WriteFile(inputPath, original, 0600)
	in, _ := os.Open(inputPath)
	defer in.Close()
	cipherPath := filepath.Join(root, "cipher.gpg")
	cipher, _ := os.OpenFile(cipherPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	defer cipher.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = runGPG(ctx, os.Getenv("NOC_GPG_BIN"), false, in, cipher, key); err != nil {
		t.Fatal(err)
	}
	recoveredKey, err := ReadStorageKey(recoveryPath)
	if err != nil {
		t.Fatal(err)
	}
	cipher.Seek(0, 0)
	var restored bytes.Buffer
	if err = runGPG(ctx, os.Getenv("NOC_GPG_BIN"), true, cipher, &restored, recoveredKey); err != nil || !bytes.Equal(restored.Bytes(), original) {
		t.Fatal("independent GnuPG key recovery failed", err)
	}
	ciphertext, _ := os.ReadFile(cipherPath)
	ciphertext[len(ciphertext)-1] ^= 1
	os.WriteFile(cipherPath, ciphertext, 0600)
	cipher.Seek(0, 0)
	if err = runGPG(ctx, os.Getenv("NOC_GPG_BIN"), true, cipher, io.Discard, recoveredKey); err == nil {
		t.Fatal("damaged encrypted packet accepted")
	}
}
