package platform

import (
	"context"
)

func (t *Tx) SummaryCounts(ctx context.Context, sites []string) (Object, error) {
	out := Object{"active_alerts": 0, "critical_alerts": 0, "unacknowledged_alerts": 0, "open_incidents": 0}
	if t.sql != nil {
		if sites == nil {
			sites = []string{}
		}
		var active, critical, unacknowledged, incidents int
		err := t.sql.QueryRow(ctx, `SELECT count(*) FILTER(WHERE data->>'state'='firing'),count(*) FILTER(WHERE data->>'state'='firing' AND data->>'severity'='critical'),count(*) FILTER(WHERE data->>'state'='firing' AND coalesce(data->>'acknowledged','false')<>'true') FROM alerts WHERE workspace_id=$1 AND (cardinality($2::text[])=0 OR data->>'site'=ANY($2::text[]))`, t.WS, sites).Scan(&active, &critical, &unacknowledged)
		if err != nil {
			return nil, err
		}
		// `coalesce(...,'open')` rather than a bare `NOT IN`: a NULL test is
		// unknown, so `state` missing from `data` would exclude the row and
		// report the incident as closed. Every other reader treats a state-less
		// incident as open -- the memory branch below, ArchiveReadiness, the
		// workspace-lifecycle constraint in migration 006 and the /summary
		// completeness guard all do -- so the SQL branch has to agree.
		err = t.sql.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE workspace_id=$1 AND coalesce(data->>'state','open') NOT IN ('resolved','closed') AND (cardinality($2::text[])=0 OR data->>'site'=ANY($2::text[]))`, t.WS, sites).Scan(&incidents)
		if err != nil {
			return nil, err
		}
		out["active_alerts"] = active
		out["critical_alerts"] = critical
		out["unacknowledged_alerts"] = unacknowledged
		out["open_incidents"] = incidents
		return out, nil
	}
	alerts, err := t.All(ctx, "alerts")
	if err != nil {
		return nil, err
	}
	for _, alert := range alerts {
		if !visible(Membership{Sites: sites}, alert) || Str(alert, "state") != "firing" {
			continue
		}
		out["active_alerts"] = Num(out, "active_alerts") + 1
		if Str(alert, "severity") == "critical" {
			out["critical_alerts"] = Num(out, "critical_alerts") + 1
		}
		// Absent and malformed acknowledgements are unacknowledged. This is the
		// same set ArchiveReadiness and the Command Center ack tracker select on
		// (`coalesce(acknowledged,'false')<>'true'`); the SQL branch above uses
		// the identical predicate. A bare `alert["acknowledged"] == false` only
		// counted the literal boolean false, so an acknowledgement stored as
		// "false" was counted as acknowledged.
		if ack := alert["acknowledged"]; ack != true && ack != "true" {
			out["unacknowledged_alerts"] = Num(out, "unacknowledged_alerts") + 1
		}
	}
	incidents, err := t.All(ctx, "incidents")
	if err != nil {
		return nil, err
	}
	for _, incident := range incidents {
		if visible(Membership{Sites: sites}, incident) && Str(incident, "state") != "resolved" && Str(incident, "state") != "closed" {
			out["open_incidents"] = Num(out, "open_incidents") + 1
		}
	}
	return out, nil
}
