package recovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

// PhysicalQuarantineInputs requires independent publication and current-authority
// authentication. Latest-checkpoint custody remains the commissioning caller's
// responsibility; this path never promotes a server or releases quarantine.
type PhysicalQuarantineInputs struct {
	Publication  PhysicalAdmissionInputs
	Installation VerifiedInstallation
	Checkpoints  map[string]evidence.Verified
}

type PhysicalCheckpointBinding struct {
	WorkspaceID string `json:"workspace_id"`
	SHA256      string `json:"checkpoint_sha256"`
}

// PhysicalQuarantineBinding is retained in the existing gate receipt, atomically
// with quarantine and its audit records. It is an origin binding, not a review.
type PhysicalQuarantineBinding struct {
	SchemaVersion              int                         `json:"schema_version"`
	Kind                       string                      `json:"kind"`
	Publication                PhysicalPublicationCheck    `json:"publication"`
	InstallationManifestSHA256 string                      `json:"installation_manifest_sha256"`
	Checkpoints                []PhysicalCheckpointBinding `json:"checkpoints"`
	ReleaseSupported           bool                        `json:"release_supported"`
}

// BindPhysicalQuarantine authenticates every carried origin and checkpoint
// without reading credentials, retained bytes or a database.
func BindPhysicalQuarantine(inputs PhysicalQuarantineInputs) (PhysicalQuarantineBinding, error) {
	var out PhysicalQuarantineBinding
	publication, err := BindPhysicalPublication(inputs.Publication)
	if err != nil {
		return out, err
	}
	i, err := inputs.Installation.Authenticated()
	if err != nil {
		return out, err
	}
	cohort := inputs.Publication.Inspection.Payload.Workspaces
	if i.InstallationID != publication.Origin.InstallationID || len(i.Workspaces) != len(cohort) || len(inputs.Checkpoints) != len(cohort) {
		return out, fmt.Errorf("complete physical/current installation/checkpoint census required")
	}
	out = PhysicalQuarantineBinding{SchemaVersion: 1, Kind: "noc.physical-quarantine-binding", Publication: publication, InstallationManifestSHA256: inputs.Installation.SHA256}
	total := 0
	for n, w := range i.Workspaces {
		v, exists := inputs.Checkpoints[w.ID]
		if !exists || cohort[n].ID != w.ID {
			return PhysicalQuarantineBinding{}, fmt.Errorf("physical/current checkpoint domain differs")
		}
		raw, err := v.AuthenticatedCheckpoint()
		if err != nil {
			return PhysicalQuarantineBinding{}, err
		}
		total += len(raw)
		p := v.Payload
		if total > MaxCheckpointBytes || v.EnvelopeSHA256 != w.CheckpointSHA256 || v.PayloadSHA256 != w.PayloadSHA256 || v.KeyID != w.CheckpointKeyID || p.DatabaseSchema != dbschema.Current || p.InstallationID != i.InstallationID || p.Workspace.ID != w.ID || p.Workspace.Name != w.Name || p.Workspace.State != w.State || p.Workspace.Version != w.Version || p.Workspace.ArchivedAt != w.ArchivedAt || p.Workspace.RetentionUntil != w.RetentionUntil || p.CaptureID != w.CaptureID || p.CapturedAt != w.CapturedAt || p.SourceCursor != w.SourceCursor {
			return PhysicalQuarantineBinding{}, fmt.Errorf("physical current checkpoint binding/budget differs")
		}
		out.Checkpoints = append(out.Checkpoints, PhysicalCheckpointBinding{w.ID, v.EnvelopeSHA256})
	}
	return out, nil
}

// QuarantinePhysicalRecovery takes the installation gate before comparison in
// READ COMMITTED. A normal writer holding the shared gate must finish first;
// every admission read then sees its commit. The exclusive gate is retained
// through quarantine, publication/current checkpoint binding and audit commit.
// Any refusal rolls back this phase. Later reconciliation failure retains it.
func QuarantinePhysicalRecovery(ctx context.Context, dsn string, inputs PhysicalQuarantineInputs, referenceFiles, inspectionFiles PhysicalFiles, reason string) (json.RawMessage, error) {
	bound, err := BindPhysicalQuarantine(inputs)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return nil, fmt.Errorf("physical quarantine reason requires 1–4000 bytes")
	}
	if bound.Publication, err = CheckPhysicalPublication(ctx, inputs.Publication, referenceFiles, inspectionFiles); err != nil {
		return nil, err
	}
	cfg, err := physicalConnection(dsn)
	if err != nil {
		return nil, err
	}
	s := inputs.Publication.Inspection.Payload.PhysicalSnapshot
	if net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))) != s.Endpoint {
		return nil, fmt.Errorf("physical quarantine connection differs from signed inspection")
	}
	if err = physicalSourceUnavailable(ctx, s.Origin.Endpoint); err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("local physical quarantine connection failed")
	}
	defer conn.Close(ctx)
	var recovering bool
	if err = conn.QueryRow(ctx, "SELECT pg_is_in_recovery()").Scan(&recovering); err != nil {
		return nil, err
	}
	if recovering {
		return nil, fmt.Errorf("promoted physical target required before quarantine locks")
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "LOCK TABLE public.schema_migrations IN SHARE MODE"); err != nil {
		return nil, err
	}
	var state string
	var previous []byte
	if err = tx.QueryRow(ctx, "SELECT state,receipt FROM public.installation_recovery WHERE singleton FOR UPDATE").Scan(&state, &previous); err != nil {
		return nil, err
	}
	if err = BackupIdentity(ctx, tx); err != nil {
		return nil, err
	}
	var owner bool
	if err = tx.QueryRow(ctx, "SELECT pg_has_role(current_user,relowner,'MEMBER') FROM pg_class WHERE oid='public.workspaces'::regclass").Scan(&owner); err != nil || !owner {
		return nil, fmt.Errorf("trusted physical recovery owner required")
	}
	binding, err := bindPromotedPhysicalTarget(ctx, tx, s)
	if err != nil {
		return nil, err
	}
	defer binding.directory.Close()
	if state == "quarantined" {
		var receipt struct {
			Admission PhysicalQuarantineBinding `json:"physical_admission"`
		}
		if err = json.Unmarshal(previous, &receipt); err != nil || !samePhysicalQuarantineBinding(receipt.Admission, bound) {
			return nil, fmt.Errorf("physical quarantine already bound to different publication/current authority")
		}
		// Fresh retained-byte checks have a new observation clock. Preserve the
		// committed clock in the durable receipt/audit comparison; only signed
		// origins and deterministic binding fields decide retry identity.
		bound = receipt.Admission
		if err = RequirePhysicalQuarantineReceiptTx(ctx, tx, json.RawMessage(previous), s.Origin.InstallationID, bound.Checkpoints[0].WorkspaceID, bound.Checkpoints[0].SHA256); err != nil {
			return nil, err
		}
		var intact bool
		if err = tx.QueryRow(ctx, `SELECT coalesce((receipt->'physical_admission'->'publication'->>'checked_at')::timestamptz>=$1::timestamptz,false)
 FROM public.installation_recovery WHERE singleton`, s.CheckedAt).Scan(&intact); err != nil {
			return nil, err
		}
		if !intact {
			return nil, fmt.Errorf("physical quarantine receipt/gate/audit linkage changed")
		}
		// A retry returns the committed receipt; it makes no fresh content-review
		// claim about the now-transformed target.
		if err = physicalSourceUnavailable(ctx, s.Origin.Endpoint); err != nil {
			return nil, err
		}
		if err = binding.recheck(); err != nil {
			return nil, err
		}
		if err = tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("physical quarantine retry commit failed: %w", err)
		}
		return json.RawMessage(previous), nil
	}
	if state != "normal" {
		return nil, fmt.Errorf("normal physical target admission required")
	}
	census, err := Census(ctx, tx)
	if err != nil || !reflect.DeepEqual(census, s.Workspaces) {
		return nil, fmt.Errorf("physical quarantine target census changed")
	}
	data, err := FingerprintDatabase(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(data, s.Data) {
		return nil, fmt.Errorf("physical quarantine target content/schema changed")
	}
	initial := bound.Checkpoints[0]
	var raw []byte
	if err = tx.QueryRow(ctx, "SELECT public.quarantine_installation($1,$2,$3,$4)", s.Origin.InstallationID, initial.WorkspaceID, initial.SHA256, reason).Scan(&raw); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `UPDATE public.installation_recovery SET receipt=receipt||jsonb_build_object('physical_admission',$1::jsonb) WHERE singleton`, mustPhysicalJSON(bound)); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO public.audit_records(workspace_id,id,actor,action,resource_id,data)
 SELECT w.id,gen_random_uuid(),'database.'||current_user,'recovery.physical_admitted',g.recovery_id::text,$1::jsonb
 FROM public.workspaces w CROSS JOIN public.installation_recovery g WHERE g.singleton`, mustPhysicalJSON(bound)); err != nil {
		return nil, err
	}
	if err = tx.QueryRow(ctx, "SELECT receipt FROM public.installation_recovery WHERE singleton").Scan(&raw); err != nil {
		return nil, err
	}
	if err = binding.recheck(); err != nil {
		return nil, err
	}
	if err = physicalSourceUnavailable(ctx, s.Origin.Endpoint); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("physical quarantine commit outcome requires inspection: %w", err)
	}
	return json.RawMessage(raw), nil
}

func samePhysicalQuarantineBinding(committed, current PhysicalQuarantineBinding) bool {
	if !validClock(committed.Publication.CheckedAt) || !validClock(current.Publication.CheckedAt) {
		return false
	}
	current.Publication.CheckedAt = committed.Publication.CheckedAt
	return reflect.DeepEqual(committed, current)
}

func mustPhysicalJSON(v PhysicalQuarantineBinding) []byte {
	// Only fixed, previously validated scalar/slice fields are encoded.
	raw, _ := json.Marshal(v)
	return raw
}

func bindPromotedPhysicalTarget(ctx context.Context, tx pgx.Tx, s PhysicalSnapshot) (*physicalHostBinding, error) {
	var recovering bool
	var directory, endpoint, database, cluster, iid, host, replay string
	var backend, version int
	var started time.Time
	if err := tx.QueryRow(ctx, `SELECT pg_is_in_recovery(),current_setting('data_directory'),host(inet_server_addr())||':'||inet_server_port()::text,pg_backend_pid(),pg_postmaster_start_time(),current_setting('server_version_num')::integer,current_database(),system_identifier::text,pg_last_wal_replay_lsn()::text FROM pg_control_system()`).Scan(&recovering, &directory, &endpoint, &backend, &started, &version, &database, &cluster, &replay); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, "SELECT id FROM public.installation_identity WHERE singleton").Scan(&iid); err != nil {
		return nil, err
	}
	host, err := os.Hostname()
	if err != nil || recovering || replay != s.ReplayLSN || directory != s.Directory.Path || endpoint != s.Endpoint || database != s.Origin.Database || cluster != s.Origin.ClusterID || iid != s.Origin.InstallationID || version != s.PostgreSQLVersion || host != s.Host || started.UTC().Format(time.RFC3339Nano) != s.PostmasterStartedAt {
		return nil, fmt.Errorf("promoted physical target differs from signed pre-quarantine inspection")
	}
	b, err := bindPhysicalHost(directory, backend, endpoint, s.Origin)
	if err != nil {
		return nil, err
	}
	st := b.info.Sys().(*syscall.Stat_t)
	if uint64(st.Dev) != s.Directory.Device || st.Ino != s.Directory.Inode || b.postmaster != s.PostmasterPID || b.bootID != s.PostmasterBootID || b.startTicks != s.PostmasterStartTicks || time.Unix(b.fileStarted, 0).UTC().Format(time.RFC3339Nano) != s.PostmasterFileStartedAt {
		b.directory.Close()
		return nil, fmt.Errorf("physical target directory/process generation changed")
	}
	return b, nil
}
