package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var errHistoryCursor = errors.New("invalid history cursor")

// Use an allowlist so this view cannot accidentally expose future receipt
// bodies, credentials or qualification narratives. Service-probe receipts have
// an explicit bounded numeric diagnostic allowlist; general metric values stay
// outside this history API.
func observationReceiptResponse(receipt Object) Object {
	result := Object{"receipt_id": Str(receipt, "receipt_id"), "source_observation_id": Str(receipt, "source_observation_id"), "disposition": Str(receipt, "disposition")}
	if code := Str(receipt, "code"); code != "" {
		result["code"] = code
	}
	return result
}

func coverageHistoryItem(receipt Object) Object {
	observation := monitoringProfile(receipt, "observation")
	result := Object{"receipt_id": Str(receipt, "receipt_id"), "source_observation_id": Str(receipt, "source_observation_id"),
		"check_key": Str(observation, "check_key"), "source_status": Str(observation, "status"), "disposition": Str(receipt, "disposition"), "code": Str(receipt, "code"),
		"sampled_at": Str(observation, "sampled_at"), "observed_at": Str(observation, "observed_at"), "received_at": Str(receipt, "received_at"),
		"profile_revision": Num(receipt, "profile_revision"), "profile_definition_hash": Str(receipt, "profile_definition_hash"),
		"collector_definition_hash": Str(receipt, "collector_definition_hash"),
		"expected_check":            receipt["expected_check"], "max_age_seconds": Num(receipt, "max_age_seconds"),
		"template_id": Str(receipt, "template_id"), "template_revision": Num(receipt, "template_revision")}
	if probe := monitoringProfile(receipt, "diagnostic"); probe != nil {
		result["diagnostic"] = publicProbeEvidence(probe)
	}
	return result
}

func (t *Tx) coverageHistoryPage(ctx context.Context, asset string, m Membership, cursor, check string, limit int) (Object, error) {
	entries := []Object{}
	sites := m.Sites
	if sites == nil {
		sites = []string{}
	}
	var anchor time.Time
	if t.sql != nil {
		if cursor != "" {
			err := t.sql.QueryRow(ctx, `SELECT created_at FROM observation_receipts WHERE workspace_id=$1 AND asset_id=$2 AND id=$3
    AND ($4='' OR data->'observation'->>'check_key'=$4)
    AND (cardinality($5::text[])=0 OR data->>'site'=ANY($5::text[]))`, t.WS, asset, cursor, check, sites).Scan(&anchor)
			if err == pgx.ErrNoRows {
				return nil, errHistoryCursor
			}
			if err != nil {
				return nil, err
			}
		}
		rows, err := t.sql.Query(ctx, `SELECT data FROM observation_receipts WHERE workspace_id=$1 AND asset_id=$2
   AND ($3='' OR (created_at,id)<($4::timestamptz,NULLIF($3,'')::uuid))
   AND ($5='' OR data->'observation'->>'check_key'=$5)
   AND (cardinality($6::text[])=0 OR data->>'site'=ANY($6::text[]))
   ORDER BY created_at DESC,id DESC LIMIT $7`, t.WS, asset, cursor, anchor, check, sites, limit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var receipt Object
			if err = json.Unmarshal(raw, &receipt); err != nil {
				return nil, err
			}
			entries = append(entries, receipt)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		for identity, receipt := range t.mem.ObservationReceipts {
			if !strings.HasPrefix(identity, t.WS+":") || Str(receipt, "asset_id") != asset || !visible(m, receipt) {
				continue
			}
			if check != "" && Str(monitoringProfile(receipt, "observation"), "check_key") != check {
				continue
			}
			if _, err := time.Parse(time.RFC3339Nano, Str(receipt, "received_at")); err != nil {
				return nil, err
			}
			entries = append(entries, Clone(receipt))
		}
		sort.Slice(entries, func(i, j int) bool {
			a, _ := time.Parse(time.RFC3339Nano, Str(entries[i], "received_at"))
			b, _ := time.Parse(time.RFC3339Nano, Str(entries[j], "received_at"))
			if a.Equal(b) {
				return Str(entries[i], "receipt_id") > Str(entries[j], "receipt_id")
			}
			return a.After(b)
		})
		if cursor != "" {
			position := -1
			for i, entry := range entries {
				if Str(entry, "receipt_id") == cursor {
					position = i
					break
				}
			}
			if position < 0 {
				return nil, errHistoryCursor
			}
			entries = entries[position+1:]
		}
	}
	next := ""
	if len(entries) > limit {
		entries = entries[:limit]
		next = Str(entries[len(entries)-1], "receipt_id")
	}
	items := []Object{}
	for _, entry := range entries {
		items = append(items, coverageHistoryItem(entry))
	}
	return Object{"asset_id": asset, "as_of": Stamp(t.now), "items": items, "next_cursor": next,
		"definition": "Retained device-attributed check receipts in admission order. Earlier unattributed receipts are excluded; this is not an availability or device-health history."}, nil
}

func (s *Server) assetCoverageHistory(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	cursor, check := r.URL.Query().Get("cursor"), r.URL.Query().Get("check_key")
	limit := 25
	if value := r.URL.Query().Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 100 {
			problem(w, 400, "invalid_request", "History limit must be 1–100.")
			return
		}
		limit = n
	}
	if cursor != "" && !validID.MatchString(cursor) || check != "" && !checkIdentity.MatchString(check) {
		problem(w, 400, "invalid_request", "Invalid history cursor or check key.")
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		asset, err := t.Get(r.Context(), "assets", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, asset) {
			return ErrNotFound
		}
		result, err = t.coverageHistoryPage(r.Context(), Str(asset, "id"), m, cursor, check, limit)
		return err
	})
	if err != nil {
		if errors.Is(err, errHistoryCursor) {
			problem(w, 400, "invalid_cursor", "History cursor is unavailable in this device and check scope.")
			return
		}
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
