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
		err := t.sql.QueryRow(ctx, `SELECT count(*) FILTER(WHERE data->>'state'='firing'),count(*) FILTER(WHERE data->>'state'='firing' AND data->>'severity'='critical'),count(*) FILTER(WHERE data->>'state'='firing' AND data->>'acknowledged'='false') FROM alerts WHERE workspace_id=$1 AND (cardinality($2::text[])=0 OR data->>'site'=ANY($2::text[]))`, t.WS, sites).Scan(&active, &critical, &unacknowledged)
		if err != nil {
			return nil, err
		}
		err = t.sql.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE workspace_id=$1 AND data->>'state' NOT IN ('resolved','closed') AND (cardinality($2::text[])=0 OR data->>'site'=ANY($2::text[]))`, t.WS, sites).Scan(&incidents)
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
		if alert["acknowledged"] == false {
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
