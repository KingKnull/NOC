package platform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/networkintel"
)

func networkSource(source Object) bool {
	return Str(source, "source_type") == "zeek" || Str(source, "source_type") == "suricata"
}
func sourceNetworkProfile(source Object) (networkintel.Profile, error) {
	p, err := networkintel.ValidateProfile(Marshal(source["network_profile"]))
	if err == nil && Str(source, "network_profile_hash") != networkintel.Hash(p) {
		err = ErrConflict
	}
	return p, err
}
func (t *Tx) networkAssetAuthority(ctx context.Context, p networkintel.Profile, site string, m Membership) error {
	for _, id := range p.Assets {
		a, err := t.Get(ctx, "assets", id)
		if err != nil || !visible(m, a) || Str(a, "site") != site {
			return ErrNotFound
		}
	}
	return nil
}
func (t *Tx) networkSourceAuthority(ctx context.Context, source Object, reader *Membership) (networkintel.Profile, error) {
	p, err := sourceNetworkProfile(source)
	if err != nil || !networkSource(source) || Str(source, "state") != "enabled" {
		return p, ErrNotFound
	}
	_, m, err := t.logApprovedAuthority(ctx, source)
	if err != nil {
		return p, err
	}
	if err = t.networkAssetAuthority(ctx, p, Str(source, "site"), m); err != nil {
		return p, err
	}
	author, err := t.sharedViewMembership(ctx, Principal{ID: Str(source, "created_by")}, false)
	if err != nil {
		return p, err
	}
	if err = t.networkAssetAuthority(ctx, p, Str(source, "site"), author); err != nil {
		return p, err
	}
	if reader != nil {
		if !visible(*reader, source) {
			return p, ErrNotFound
		}
		err = t.networkAssetAuthority(ctx, p, Str(source, "site"), *reader)
	}
	return p, err
}

// Bounded authoritative source metadata, never a VictoriaLogs search result.
func (t *Tx) networkSources(ctx context.Context) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind='source' AND data->>'source_type' IN ('zeek','suricata') ORDER BY id LIMIT 21`, t.WS)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var o Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for _, o := range t.mem.Rows[t.WS]["log:source"] {
		if networkSource(o) {
			out = append(out, Clone(o))
			if len(out) > networkintel.SourceLimit {
				break
			}
		}
	}
	return out, nil
}
func (t *Tx) networkReceipts(ctx context.Context, source string) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, `SELECT data FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND data->>'source_id'=$2 ORDER BY id LIMIT 5001`, t.WS, source)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var o Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for _, o := range t.mem.Rows[t.WS]["log:receipt"] {
		if Str(o, "source_id") == source {
			out = append(out, Clone(o))
			if len(out) > networkintel.RecordLimit {
				break
			}
		}
	}
	return out, nil
}
func (t *Tx) stageNetworkRecord(ctx context.Context, source, receipt Object, raw []byte) error {
	if !networkSource(source) {
		return nil
	}
	p, err := t.networkSourceAuthority(ctx, source, nil)
	if err != nil {
		return err
	}
	r, err := networkintel.Parse(raw, p, Str(source, "source_type"), t.now)
	if err != nil {
		return fmt.Errorf("%w: %v", errLogInput, err)
	}
	rows, err := t.networkReceipts(ctx, Str(source, "id"))
	if err != nil {
		return err
	}
	if len(rows) >= networkintel.RecordLimit {
		return logintel.ErrCapacity
	}
	receipt["network_record"], receipt["network_sha256"] = r, networkintel.Hash(r)
	return nil
}
func networkReceiptRecord(receipt, source Object, p networkintel.Profile, now time.Time) (networkintel.Record, error) {
	r, err := networkintel.Parse(Marshal(receipt["network_record"]), p, Str(source, "source_type"), now)
	if err != nil || networkintel.Hash(r) != Str(receipt, "network_sha256") || Str(receipt, "source_id") != Str(source, "id") || Str(receipt, "site") != Str(source, "site") {
		return r, ErrConflict
	}
	return r, nil
}
func (t *Tx) commitNetworkRecord(ctx context.Context, source, receipt Object, original logintel.Event) error {
	if receipt["network_record"] == nil {
		if networkSource(source) {
			return ErrConflict
		}
		return nil
	}
	p, err := t.networkSourceAuthority(ctx, source, nil)
	if err != nil {
		return err
	}
	r, err := networkReceiptRecord(receipt, source, p, t.now)
	if err != nil {
		return err
	}
	raw := []byte(original.RawMessage)
	if original.RawBase64 != "" {
		raw, err = base64.StdEncoding.DecodeString(original.RawBase64)
		if err != nil {
			return err
		}
	}
	parsed, err := networkintel.Parse(raw, p, Str(source, "source_type"), t.now)
	if err != nil || networkintel.Hash(parsed) != networkintel.Hash(r) || original.RawSHA256 != Str(receipt, "payload_sha256") {
		return logintel.ErrIdentityConflict
	}
	if r.Kind != "alert" {
		return nil
	}
	id := logEventID(t.WS, Str(source, "id"), "network-finding:"+Str(receipt, "id"))
	old, err := t.logGet(ctx, "detection", id)
	if err == nil {
		if Str(old, "receipt_id") != Str(receipt, "id") || Str(old, "network_sha256") != networkintel.Hash(r) {
			return ErrConflict
		}
		return nil
	}
	if err != ErrNotFound {
		return err
	}
	f := NewObject(t.now, Object{"origin": "network_point", "source_id": Str(source, "id"), "receipt_id": Str(receipt, "id"), "site": Str(source, "site"), "network_profile_hash": networkintel.Hash(p), "network_sha256": networkintel.Hash(r), "network_record": r, "name": r.Fields["signature"], "state": "new", "owner_id": "", "disposition": "", "observed_at": r.ObservedAt, "timeline": []Object{}, "incident_links": []Object{}})
	f["id"] = id
	if err = t.logPut(ctx, "detection", f, 0); err != nil {
		return err
	}
	return t.Audit(ctx, "collector:"+Str(source, "id"), "network.finding.recorded", id, Object{"receipt_id": Str(receipt, "id"), "signature_id": r.Fields["signature_id"], "automatic_effects": false})
}
