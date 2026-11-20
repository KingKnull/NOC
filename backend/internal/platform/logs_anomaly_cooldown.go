package platform

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/logintel"
)

// Called only inside the serialized workspace commit. Existing retained paged
// anomalies are the authority, including after restart; no process-local fence.
func (t *Tx) anomalyCooldown(ctx context.Context, detector detectorRecord, anomaly logintel.Anomaly) (Object, error) {
	if detector.CooldownSeconds == 0 {
		return nil, nil
	}
	cutoff := t.now.Add(-time.Duration(detector.CooldownSeconds) * time.Second)
	eligible := func(row Object) bool {
		if Str(row, "detector_id") != detector.ID || Str(row, "site") != anomaly.Site || Str(row, "group_key") != anomaly.GroupKey || Str(row, "alert_routing") != "active" || Str(row, "alert_id") == "" {
			return false
		}
		// A new critical deviation may escalate an earlier warning.
		if anomaly.Severity == logintel.SeverityCritical && Str(row, "severity") != logintel.SeverityCritical {
			return false
		}
		at, err := time.Parse(time.RFC3339Nano, Str(row, "detected_at"))
		return err == nil && at.After(cutoff)
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind='anomaly'
 AND data->>'detector_id'=$2 AND COALESCE(data->>'site','')=$3 AND data->>'group_key'=$4
 AND data->>'alert_routing'='active' AND COALESCE(data->>'alert_id','')<>''
 AND NULLIF(data->>'detected_at','')::timestamptz>$5
 AND ($6<>'critical' OR data->>'severity'='critical')
 ORDER BY NULLIF(data->>'detected_at','')::timestamptz DESC, id LIMIT 1`, t.WS, detector.ID, anomaly.Site, anomaly.GroupKey, cutoff, anomaly.Severity).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var row Object
		if err = json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		return row, nil
	}
	var selected Object
	for _, row := range t.mem.Rows[t.WS]["log:anomaly"] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if eligible(row) && (selected == nil || Str(row, "detected_at") > Str(selected, "detected_at")) {
			selected = row
		}
	}
	return selected, nil
}

func (t *Tx) suppressAnomalyNotification(ctx context.Context, record, previous Object, cooldown int) error {
	previousAt, err := time.Parse(time.RFC3339Nano, Str(previous, "detected_at"))
	if err != nil {
		return err
	}
	record["alert_routing"] = "cooldown_suppressed"
	record["cooldown_alert_id"] = Str(previous, "alert_id")
	record["cooldown_until"] = Stamp(previousAt.Add(time.Duration(cooldown) * time.Second))
	if err = t.logPut(ctx, "anomaly", record, Num(record, "version")); err != nil {
		return err
	}
	return t.Audit(ctx, "anomaly-worker", "logs.anomaly.notification_suppressed", Str(record, "id"), Object{"reason": "cooldown", "prior_alert_id": record["cooldown_alert_id"], "cooldown_until": record["cooldown_until"]})
}
