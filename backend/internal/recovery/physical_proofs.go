package recovery

import (
	"crypto/ed25519"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

const PhysicalScope = "local_paused_physical_target_with_complete_fingerprints"
const MaxPhysicalLogBytes int64 = 16 << 20
const MaxPhysicalInventoryBytes int64 = 4 << 20

var restorePointName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,62}$`)

// PhysicalTarget specifies a recovery boundary; PostgreSQL ignores inclusivity
// for named targets, so only its canonical true value is accepted there.
type PhysicalTarget struct {
	Kind      string `json:"kind"`
	Value     string `json:"value"`
	Inclusive bool   `json:"inclusive"`
	Timeline  uint32 `json:"timeline"`
}

func (s PhysicalTarget) Validate() error {
	if s.Timeline == 0 {
		return fmt.Errorf("explicit physical source timeline required")
	}
	switch s.Kind {
	case "time":
		at, err := time.Parse(time.RFC3339Nano, s.Value)
		if err != nil || at.UTC().Format(time.RFC3339Nano) != s.Value || at.Nanosecond()%1000 != 0 {
			return fmt.Errorf("canonical UTC target with PostgreSQL microsecond precision required")
		}
	case "name":
		if !restorePointName.MatchString(s.Value) || !s.Inclusive {
			return fmt.Errorf("bounded named target with canonical inclusivity required")
		}
	default:
		return fmt.Errorf("supported explicit physical time/name target required")
	}
	return nil
}

func physicalPath(s string) bool {
	return len(s) > 1 && len(s) <= 4096 && filepath.IsAbs(s) && filepath.Clean(s) == s && !strings.ContainsAny(s, "\x00\r\n")
}
func physicalEndpoint(s string) bool {
	host, port, err := net.SplitHostPort(s)
	n, parseErr := strconv.Atoi(port)
	return err == nil && parseErr == nil && host == "127.0.0.1" && n > 0 && n <= 65535 && s == net.JoinHostPort(host, strconv.Itoa(n))
}

// The source origin is an independently reviewed declaration. Inspection proves
// the declared local endpoint refuses connections at observation time, not
// irreversible fencing or survival of source host/media/key loss.
type PhysicalOrigin struct {
	Directory      string `json:"directory"`
	Endpoint       string `json:"endpoint"`
	ClusterID      string `json:"cluster_id"`
	InstallationID string `json:"installation_id"`
	Database       string `json:"database"`
}

func (s PhysicalOrigin) Validate() error {
	if !physicalPath(s.Directory) || !physicalEndpoint(s.Endpoint) || !clusterID.MatchString(s.ClusterID) || !evidence.UUID.MatchString(s.InstallationID) || strings.TrimSpace(s.Database) == "" || len(s.Database) > 63 || strings.ContainsAny(s.Database, "\x00\r\n") {
		return fmt.Errorf("complete declared physical source origin required")
	}
	return nil
}

type PhysicalDirectory struct {
	Path   string `json:"path"`
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

type PhysicalRecoveryLog struct {
	SHA256        string `json:"sha256"`
	Bytes         int64  `json:"bytes"`
	StartupPID    int    `json:"startup_pid"`
	BoundaryKind  string `json:"boundary_kind"`
	BoundaryEvent string `json:"boundary_event"`
	BoundaryTime  string `json:"boundary_time"`
	TargetPaused  bool   `json:"target_paused"`
}

// The snapshot records observed state and byte hashes. It is not a signed
// backup publication or a claim that source declarations/custody were verified.
type PhysicalSnapshot struct {
	SchemaVersion             int                 `json:"schema_version"`
	Kind                      string              `json:"kind"`
	ID                        string              `json:"id"`
	Scope                     string              `json:"scope"`
	Origin                    PhysicalOrigin      `json:"origin"`
	Target                    PhysicalTarget      `json:"target"`
	BundleSHA256              string              `json:"bundle_sha256"`
	BundleBytes               int64               `json:"bundle_bytes"`
	InventorySHA256           string              `json:"inventory_sha256"`
	InventoryBytes            int64               `json:"inventory_bytes"`
	DatabaseSchema            int                 `json:"database_schema"`
	PostgreSQLVersion         int                 `json:"postgresql_version"`
	Host                      string              `json:"host"`
	Directory                 PhysicalDirectory   `json:"directory"`
	Endpoint                  string              `json:"endpoint"`
	PostmasterPID             int                 `json:"postmaster_pid"`
	PostmasterBootID          string              `json:"postmaster_boot_id"`
	PostmasterStartTicks      uint64              `json:"postmaster_start_ticks"`
	PostmasterStartedAt       string              `json:"postmaster_started_at"`
	PostmasterFileStartedAt   string              `json:"postmaster_pid_file_started_at"`
	ReplayLSN                 string              `json:"replay_lsn"`
	Log                       PhysicalRecoveryLog `json:"log"`
	CheckedAt                 string              `json:"checked_at"`
	CheckedBy                 string              `json:"checked_by"`
	SourceEndpointUnavailable bool                `json:"source_endpoint_unavailable"`
	DataVerified              bool                `json:"data_verified"`
	ArtifactBytesVerified     bool                `json:"artifact_bytes_verified"`
	Workspaces                []WorkspaceProof    `json:"workspaces"`
	Data                      DatabaseProof       `json:"data"`
	ReleaseSupported          bool                `json:"release_supported"`
}

func (s PhysicalSnapshot) validate(kind string) error {
	if s.SchemaVersion != 1 || s.Kind != kind || !evidence.UUID.MatchString(s.ID) || s.Scope != PhysicalScope || !digest.MatchString(s.BundleSHA256) || s.BundleBytes < 5 || s.BundleBytes > MaxArchiveBytes || !digest.MatchString(s.InventorySHA256) || s.InventoryBytes < 2 || s.InventoryBytes > MaxPhysicalInventoryBytes || s.DatabaseSchema != dbschema.Current || s.PostgreSQLVersion < 170000 || s.PostgreSQLVersion >= 180000 || strings.TrimSpace(s.Host) == "" || len(s.Host) > 256 || !physicalPath(s.Directory.Path) || s.Directory.Device == 0 || s.Directory.Inode == 0 || !physicalEndpoint(s.Endpoint) || s.Endpoint == s.Origin.Endpoint || s.Directory.Path == s.Origin.Directory || s.PostmasterPID < 1 || !validClock(s.PostmasterStartedAt) || !lsn.MatchString(s.ReplayLSN) || !validClock(s.CheckedAt) || strings.TrimSpace(s.CheckedBy) == "" || len(s.CheckedBy) > 256 || !s.SourceEndpointUnavailable || !s.DataVerified || !s.ArtifactBytesVerified || s.ReleaseSupported {
		return fmt.Errorf("invalid complete paused physical snapshot")
	}
	if err := s.Origin.Validate(); err != nil {
		return err
	}
	if err := s.Target.Validate(); err != nil {
		return err
	}
	log := s.Log
	if !digest.MatchString(log.SHA256) || log.Bytes < 1 || log.Bytes > MaxPhysicalLogBytes || log.StartupPID < 1 || log.StartupPID == s.PostmasterPID || !log.TargetPaused {
		return fmt.Errorf("current target-stop/end-of-recovery log identity required")
	}
	if s.Target.Kind == "name" {
		if log.BoundaryKind != "name" || log.BoundaryEvent != "restore_point" || log.BoundaryTime != "" {
			return fmt.Errorf("named physical boundary evidence differs")
		}
	} else {
		at, err := time.Parse(time.RFC3339Nano, log.BoundaryTime)
		target, _ := time.Parse(time.RFC3339Nano, s.Target.Value)
		if err != nil || at.UTC().Format(time.RFC3339Nano) != log.BoundaryTime || at.Nanosecond()%1000 != 0 || (log.BoundaryEvent != "commit" && log.BoundaryEvent != "abort") || (log.BoundaryKind != "before" && log.BoundaryKind != "after") || (log.BoundaryKind == "before" && (at.Before(target) || (s.Target.Inclusive && at.Equal(target)))) || (log.BoundaryKind == "after" && (!s.Target.Inclusive || !at.Equal(target))) {
			return fmt.Errorf("physical commit boundary does not match target inclusivity")
		}
	}
	checked, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	started, _ := time.Parse(time.RFC3339Nano, s.PostmasterStartedAt)
	fileStarted, err := time.Parse(time.RFC3339Nano, s.PostmasterFileStartedAt)
	if err != nil || fileStarted.Nanosecond() != 0 || !validClock(s.PostmasterFileStartedAt) || fileStarted.After(checked) || !evidence.UUID.MatchString(s.PostmasterBootID) || s.PostmasterStartTicks == 0 {
		return fmt.Errorf("independent postmaster clocks and kernel process identity required")
	}
	if started.After(checked) || len(s.Workspaces) < 1 || len(s.Workspaces) > MaxWorkspaces {
		return fmt.Errorf("physical snapshot clock/census differs")
	}
	previous := ""
	for _, w := range s.Workspaces {
		if !validWorkspace(w) || w.ID <= previous {
			return fmt.Errorf("invalid complete physical workspace census")
		}
		previous = w.ID
	}
	return s.Data.Validate()
}

type PhysicalReferenceSource struct{ PhysicalSnapshot }

func (s PhysicalReferenceSource) Validate() error { return s.validate("noc.physical-reference-source") }

type PhysicalInspectionSource struct {
	PhysicalSnapshot
	ReferenceID     string `json:"reference_id"`
	ReferenceSHA256 string `json:"reference_sha256"`
}

func (s PhysicalInspectionSource) Validate() error {
	if err := s.validate("noc.physical-inspection-source"); err != nil {
		return err
	}
	if !evidence.UUID.MatchString(s.ReferenceID) || s.ReferenceID == s.ID || !digest.MatchString(s.ReferenceSHA256) {
		return fmt.Errorf("separate authenticated physical reference required")
	}
	return nil
}

func (s PhysicalInspectionSource) Matches(v VerifiedPhysicalReference) error {
	if err := s.Validate(); err != nil {
		return err
	}
	r, err := v.Authenticated()
	if err != nil {
		return err
	}
	if s.ReferenceID != r.ID || s.ReferenceSHA256 != v.SHA256 || s.Origin != r.Origin || s.Target != r.Target || s.BundleSHA256 != r.BundleSHA256 || s.BundleBytes != r.BundleBytes || s.InventorySHA256 != r.InventorySHA256 || s.InventoryBytes != r.InventoryBytes || s.Host != r.Host || s.Directory.Path == r.Directory.Path || (s.Directory.Device == r.Directory.Device && s.Directory.Inode == r.Directory.Inode) || s.Endpoint == r.Endpoint || s.PostgreSQLVersion != r.PostgreSQLVersion {
		return fmt.Errorf("physical inspection reference/target/isolation binding differs")
	}
	if s.ReplayLSN != r.ReplayLSN || s.Log.BoundaryKind != r.Log.BoundaryKind || s.Log.BoundaryEvent != r.Log.BoundaryEvent || s.Log.BoundaryTime != r.Log.BoundaryTime {
		return fmt.Errorf("physical inspection replay/stop boundary differs from signed reference")
	}
	if s.PostmasterBootID == r.PostmasterBootID && s.PostmasterPID == r.PostmasterPID && s.PostmasterStartTicks == r.PostmasterStartTicks {
		return fmt.Errorf("physical inspection requires a separate postmaster process")
	}
	checked, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	refAt, _ := time.Parse(time.RFC3339Nano, r.CheckedAt)
	if refAt.After(checked.Add(5 * time.Minute)) {
		return fmt.Errorf("physical reference is from the future")
	}
	a, _ := evidence.Canonical(s.Workspaces)
	b, _ := evidence.Canonical(r.Workspaces)
	c, _ := evidence.Canonical(s.Data)
	d, _ := evidence.Canonical(r.Data)
	if string(a) != string(b) || string(c) != string(d) {
		return fmt.Errorf("physical target differs from complete signed reference")
	}
	return nil
}

type VerifiedPhysicalReference struct {
	Payload PhysicalReferenceSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealPhysicalReference(s PhysicalReferenceSource, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("physical reference clock is ahead of signer")
	}
	return seal("noc.physical-reference-manifest", s, key, now)
}
func VerifyPhysicalReference(raw []byte, key ed25519.PublicKey, expected string, now time.Time) (VerifiedPhysicalReference, error) {
	var s PhysicalReferenceSource
	if err := verify("noc.physical-reference-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPhysicalReference{}, err
	}
	if err := s.Validate(); err != nil {
		return VerifiedPhysicalReference{}, err
	}
	return VerifiedPhysicalReference{s, expected, append([]byte(nil), raw...), append(ed25519.PublicKey(nil), key...)}, nil
}
func (v VerifiedPhysicalReference) Authenticated() (PhysicalReferenceSource, error) {
	b, err := VerifyPhysicalReference(v.raw, v.key, v.SHA256, time.Now())
	if err != nil {
		return PhysicalReferenceSource{}, err
	}
	a, _ := evidence.Canonical(v.Payload)
	c, _ := evidence.Canonical(b.Payload)
	if string(a) != string(c) {
		return PhysicalReferenceSource{}, fmt.Errorf("verified physical reference metadata changed")
	}
	return b.Payload, nil
}

type VerifiedPhysicalInspection struct {
	Payload PhysicalInspectionSource
	SHA256  string
	raw     []byte
	key     ed25519.PublicKey
}

func SealPhysicalInspection(s PhysicalInspectionSource, v VerifiedPhysicalReference, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if err := s.Matches(v); err != nil {
		return nil, err
	}
	at, _ := time.Parse(time.RFC3339Nano, s.CheckedAt)
	if at.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("physical inspection clock is ahead of signer")
	}
	return seal("noc.physical-inspection-manifest", s, key, now)
}
func VerifyPhysicalInspection(raw []byte, key ed25519.PublicKey, expected string, v VerifiedPhysicalReference, now time.Time) (VerifiedPhysicalInspection, error) {
	var s PhysicalInspectionSource
	if err := verify("noc.physical-inspection-manifest", raw, key, expected, now, &s); err != nil {
		return VerifiedPhysicalInspection{}, err
	}
	if err := s.Matches(v); err != nil {
		return VerifiedPhysicalInspection{}, err
	}
	return VerifiedPhysicalInspection{s, expected, append([]byte(nil), raw...), append(ed25519.PublicKey(nil), key...)}, nil
}
func (v VerifiedPhysicalInspection) Authenticated(ref VerifiedPhysicalReference) (PhysicalInspectionSource, error) {
	b, err := VerifyPhysicalInspection(v.raw, v.key, v.SHA256, ref, time.Now())
	if err != nil {
		return PhysicalInspectionSource{}, err
	}
	a, _ := evidence.Canonical(v.Payload)
	c, _ := evidence.Canonical(b.Payload)
	if string(a) != string(c) {
		return PhysicalInspectionSource{}, fmt.Errorf("verified physical inspection metadata changed")
	}
	return b.Payload, nil
}
