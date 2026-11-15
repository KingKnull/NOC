package sentinel

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"

	"noc.local/platform/internal/spoolpublish"
)

// Identity state has independent enrollment/renewal/configuration authority.
// Unknown staging is evidence, never permission to generate another credential.
func inspectIdentityDirectory(dir, lock *os.File) (map[string]bool, error) {
	fd, err := syscall.Openat(int(dir.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	scan := os.NewFile(uintptr(fd), "identity-inspection")
	defer scan.Close()
	limits := map[string]int{"pending.json": 16 << 10, "identity.json": 64 << 10, "renewal.json": 128 << 10, "applied.yaml": MaxApprovedConfigurationBytes}
	seen := map[string]bool{}
	candidates := 0
	for {
		entries, e := scan.ReadDir(8)
		for _, entry := range entries {
			name := entry.Name()
			if seen[name] || len(seen) >= 6 {
				return nil, ErrQueueIntegrity
			}
			seen[name] = true
			if name == "instance.lock" {
				continue
			}
			limit, known := limits[name]
			if strings.HasPrefix(name, spoolpublish.Prefix+"renewal.json~") || strings.HasPrefix(name, spoolpublish.Prefix+"identity.json~") || strings.HasPrefix(name, spoolpublish.Prefix+"applied.yaml~") {
				candidates++
				if candidates > 1 {
					return nil, ErrQueueIntegrity
				}
				limit = MaxApprovedConfigurationBytes
				known = true
			}
			if !known {
				return nil, ErrQueueIntegrity
			}
			if _, err = spoolpublish.ReadPrivate(dir, name, limit); err != nil {
				return nil, err
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
	}
	if !seen["instance.lock"] || lock == nil {
		return nil, ErrQueueIntegrity
	}
	f, err := openAt(dir, "instance.lock", syscall.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	named, err := f.Stat()
	if err != nil {
		return nil, err
	}
	held, err := lock.Stat()
	if err != nil {
		return nil, err
	}
	stat, ok := held.Sys().(*syscall.Stat_t)
	if !ok || !held.Mode().IsRegular() || held.Size() != 0 || held.Mode().Perm()&0077 != 0 || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 || !os.SameFile(named, held) {
		return nil, ErrQueueIntegrity
	}
	return seen, nil
}

func (p pendingEnrollment) validate(c ControlPlaneConfig, hostname, tokenHash string) error {
	if p.Format != 1 || p.WorkspaceID != c.WorkspaceID || p.Origin != c.Origin || !IsSHA256(p.TokenSHA256) || p.TokenSHA256 != tokenHash || p.Request.Hostname != hostname || hostname == "" || len(hostname) > 253 || strings.ContainsAny(hostname, "\x00\r\n\t ") || p.Request.ProtocolVersion != ProtocolVersion {
		return errors.New("sentinel_pending_enrollment_conflict")
	}
	block, rest := pem.Decode([]byte(p.PrivateKeyPEM))
	if block == nil || block.Type != "PRIVATE KEY" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("sentinel_pending_enrollment_key_invalid")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	private, ok := key.(ed25519.PrivateKey)
	if err != nil || !ok || len(private) != ed25519.PrivateKeySize {
		return errors.New("sentinel_pending_enrollment_key_invalid")
	}
	block, rest = pem.Decode([]byte(p.Request.CSRPEM))
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("sentinel_pending_enrollment_csr_invalid")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil || csr.Subject.CommonName != hostname {
		return errors.New("sentinel_pending_enrollment_csr_invalid")
	}
	pub, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil || !bytes.Equal(pub, csr.RawSubjectPublicKeyInfo) {
		return errors.New("sentinel_pending_enrollment_key_csr_conflict")
	}
	return nil
}

// Sync exact initial files before removing only a matching intent. A pending
// enrollment never authorizes replacing or rolling back a renewed manifest.
func reconcileInitialEnrollment(dir, lock *os.File, c ControlPlaneConfig, bundle identityBundle, identityRaw []byte) error {
	entries, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return err
	}
	if !entries["pending.json"] {
		return nil
	}
	if bundle.Format != 1 || entries["applied.yaml"] || entries["renewal.json"] || hasIdentityCandidate(entries) {
		return ErrQueueIntegrity
	}
	pendingRaw, err := spoolpublish.ReadPrivate(dir, "pending.json", 16<<10)
	if err != nil {
		return err
	}
	var pending pendingEnrollment
	if err = DecodeStrictJSON(pendingRaw, &pending, 16<<10); err != nil {
		return err
	}
	if err = pending.validate(c, pending.Request.Hostname, pending.TokenSHA256); err != nil {
		return err
	}
	if bundle.Origin != pending.Origin || bundle.PrivateKeyPEM != pending.PrivateKeyPEM || bundle.Enrollment.WorkspaceID != pending.WorkspaceID {
		return ErrQueueIntegrity
	}
	// validateIdentity has already checked the certificate matches this key,
	// its origin/workspace binding, expiry, SANs and initial history.
	for _, file := range []struct {
		name  string
		raw   []byte
		limit int
	}{{"identity.json", identityRaw, 64 << 10}, {"pending.json", pendingRaw, 16 << 10}} {
		f, e := openAt(dir, file.name, syscall.O_RDONLY)
		if e != nil {
			return e
		}
		raw, e := readFileBounded(f, file.limit, true)
		if e == nil && !bytes.Equal(raw, file.raw) {
			e = ErrQueueIntegrity
		}
		if e == nil {
			e = f.Sync()
		}
		e = errors.Join(e, f.Close())
		if e != nil {
			return e
		}
	}
	if err = dir.Sync(); err != nil {
		return err
	}
	rechecked, err := inspectIdentityDirectory(dir, lock)
	if err != nil {
		return err
	}
	if rechecked["applied.yaml"] || rechecked["renewal.json"] || !rechecked["identity.json"] || !rechecked["pending.json"] {
		return ErrQueueIntegrity
	}
	for _, file := range []struct {
		name  string
		raw   []byte
		limit int
	}{{"identity.json", identityRaw, 64 << 10}, {"pending.json", pendingRaw, 16 << 10}} {
		raw, e := spoolpublish.ReadPrivate(dir, file.name, file.limit)
		if e != nil || !bytes.Equal(raw, file.raw) {
			return errors.Join(ErrQueueIntegrity, e)
		}
	}
	if err = syscall.Unlinkat(int(dir.Fd()), "pending.json"); err != nil {
		return err
	}
	return dir.Sync()
}
