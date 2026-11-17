package recovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"reflect"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// WithPhysicalReviewSnapshots authenticates all publication/current origins
// before connections, then keeps fresh reference/target process checks and all
// original-row comparison reads inside the same read-only repeatable snapshots.
// No promotion, quarantine mutation or operational release is performed.
func WithPhysicalReviewSnapshots(ctx context.Context, dsn, referenceDSN string, inputs PhysicalQuarantineInputs, referenceFiles, inspectionFiles PhysicalFiles, inspect func(pgx.Tx, pgx.Tx, []any) error) error {
	bound, err := BindPhysicalQuarantine(inputs)
	if err != nil {
		return err
	}
	if bound.Publication, err = CheckPhysicalPublication(ctx, inputs.Publication, referenceFiles, inspectionFiles); err != nil {
		return err
	}
	s := inputs.Publication.Inspection.Payload.PhysicalSnapshot
	r := inputs.Publication.Reference.Payload.PhysicalSnapshot
	open := func(connection string, endpoint string) (*pgx.Conn, error) {
		cfg, err := physicalConnection(connection)
		if err != nil {
			return nil, err
		}
		if net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))) != endpoint {
			return nil, fmt.Errorf("physical review connection differs from independently signed endpoint")
		}
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			return nil, fmt.Errorf("private physical review connection failed")
		}
		return conn, nil
	}
	if err = physicalSourceUnavailable(ctx, s.Origin.Endpoint); err != nil {
		return err
	}
	ref, err := open(referenceDSN, r.Endpoint)
	if err != nil {
		return err
	}
	defer ref.Close(ctx)
	current, err := open(dsn, s.Endpoint)
	if err != nil {
		return err
	}
	defer current.Close(ctx)
	refTx, err := ref.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer refTx.Rollback(ctx)
	tx, err := current.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, transaction := range []pgx.Tx{refTx, tx} {
		if err = BackupIdentity(ctx, transaction); err != nil {
			return err
		}
	}
	// Existing binding requires promotion; check the reference's equivalent
	// identity with its mandatory paused recovery state separately below.
	targetHost, err := bindPromotedPhysicalTarget(ctx, tx, s)
	if err != nil {
		return err
	}
	defer targetHost.directory.Close()
	checkReference := func() error {
		var recovering, paused bool
		var directory, endpoint, database, cluster, replay, iid string
		var backend, version int
		var started time.Time
		if err := refTx.QueryRow(ctx, `SELECT pg_is_in_recovery(),pg_is_wal_replay_paused(),current_setting('data_directory'),host(inet_server_addr())||':'||inet_server_port()::text,pg_backend_pid(),pg_postmaster_start_time(),current_setting('server_version_num')::integer,current_database(),system_identifier::text,pg_last_wal_replay_lsn()::text FROM pg_control_system()`).Scan(&recovering, &paused, &directory, &endpoint, &backend, &started, &version, &database, &cluster, &replay); err != nil {
			return err
		}
		if err := refTx.QueryRow(ctx, "SELECT id FROM public.installation_identity WHERE singleton").Scan(&iid); err != nil {
			return err
		}
		host, err := os.Hostname()
		if err != nil || !recovering || !paused || directory != r.Directory.Path || endpoint != r.Endpoint || database != r.Origin.Database || cluster != r.Origin.ClusterID || replay != r.ReplayLSN || iid != r.Origin.InstallationID || version != r.PostgreSQLVersion || host != r.Host || started.UTC().Format(time.RFC3339Nano) != r.PostmasterStartedAt {
			return fmt.Errorf("fresh physical original reference identity/replay changed")
		}
		if err = physicalSettings(ctx, refTx, r.Target); err != nil {
			return err
		}
		b, err := bindPhysicalHost(directory, backend, endpoint, r.Origin)
		if err != nil {
			return err
		}
		defer b.directory.Close()
		st := b.info.Sys().(*syscall.Stat_t)
		if uint64(st.Dev) != r.Directory.Device || st.Ino != r.Directory.Inode || b.postmaster != r.PostmasterPID || b.bootID != r.PostmasterBootID || b.startTicks != r.PostmasterStartTicks || time.Unix(b.fileStarted, 0).UTC().Format(time.RFC3339Nano) != r.PostmasterFileStartedAt {
			return fmt.Errorf("physical original reference process changed")
		}
		log, err := os.Stat(referenceFiles.RecoveryLog)
		if err != nil {
			return err
		}
		active, err := os.Stat(fmt.Sprintf("/proc/%d/fd/2", b.postmaster))
		if err != nil || !os.SameFile(active, log) {
			return fmt.Errorf("physical original reference log is not active postmaster stderr")
		}
		return b.recheck()
	}
	if err = checkReference(); err != nil {
		return err
	}
	census, err := Census(ctx, refTx)
	if err != nil {
		return err
	}
	data, err := FingerprintDatabase(ctx, refTx)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(census, r.Workspaces) || !reflect.DeepEqual(data, r.Data) {
		return fmt.Errorf("fresh physical original reference complete census/content differs")
	}
	var state, rid, iid, workspace, hash, reason string
	var started time.Time
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT state,recovery_id::text,installation_id::text,workspace_id::text,checkpoint_hash,reason,started_at,receipt FROM public.installation_recovery WHERE singleton`).Scan(&state, &rid, &iid, &workspace, &hash, &reason, &started, &raw); err != nil {
		return err
	}
	if state != "quarantined" || iid != s.Origin.InstallationID {
		return fmt.Errorf("matching physical quarantine required for original review")
	}
	var committed struct {
		Admission PhysicalQuarantineBinding `json:"physical_admission"`
	}
	if err = json.Unmarshal(raw, &committed); err != nil {
		return err
	}
	if !samePhysicalQuarantineBinding(committed.Admission, bound) {
		return fmt.Errorf("physical review durable publication/current cohort changed")
	}
	for _, c := range bound.Checkpoints {
		if err = RequirePhysicalQuarantineReceiptTx(ctx, tx, raw, iid, c.WorkspaceID, c.SHA256); err != nil {
			return err
		}
	}
	if err = inspect(refTx, tx, []any{rid, iid, workspace, hash, reason, started, raw}); err != nil {
		return err
	}
	if err = checkReference(); err != nil {
		return err
	}
	if err = targetHost.recheck(); err != nil {
		return err
	}
	finalHost, err := bindPromotedPhysicalTarget(ctx, tx, s)
	if err != nil {
		return err
	}
	finalHost.directory.Close()
	if err = physicalSourceUnavailable(ctx, s.Origin.Endpoint); err != nil {
		return err
	}
	if _, err = CheckPhysicalPublication(ctx, inputs.Publication, referenceFiles, inspectionFiles); err != nil {
		return err
	}
	if err = refTx.Commit(ctx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
