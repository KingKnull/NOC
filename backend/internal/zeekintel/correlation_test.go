package zeekintel

import "testing"

func sighting(sensor, run, uid, origin, respond, service, state string) Sighting {
	return Sighting{Deployment: "prod-core", SensorKey: sensor, RunKey: run, UID: uid,
		Origin: origin, Respond: respond, Service: service,
		WindowFrom: "2026-11-17T09:00:00Z", WindowTo: "2026-11-17T10:00:00Z", State: state}
}

func TestCorrelateCountsSensorsNotUIDs(t *testing.T) {
	// The same connection seen by two sensors carries two different Zeek UIDs.
	// Correlation must count two sightings, never claim they are one session, and
	// never expose a bare UID as the flow's identity.
	result := Correlate([]Sighting{
		sighting("sensor-a", "run-1", "Ca1", "192.0.2.10", "192.0.2.20", "http", SeenTerminal),
		sighting("sensor-b", "run-9", "Cb9", "192.0.2.10", "192.0.2.20", "http", SeenTerminal),
	})
	if len(result.Flows) != 1 {
		t.Fatalf("one five-tuple: %v", result.Flows)
	}
	flow := result.Flows[0]
	if flow.SensorCount != 2 || flow.SightingCount != 2 || result.MultiSensor != 1 || result.SingleSensor != 0 {
		t.Fatalf("two sensors, two sightings: %+v", flow)
	}
	if flow.FlowKey[0:4] != "zfc-" {
		t.Fatalf("flow key must be derived and namespaced: %q", flow.FlowKey)
	}
	for _, key := range flow.Sightings {
		if key == "Ca1" || key == "Cb9" {
			t.Fatalf("a bare UID must never identify a flow: %v", flow.Sightings)
		}
	}
	if len(flow.Sensors) != 2 || flow.Sensors[0] != "sensor-a" || flow.Sensors[1] != "sensor-b" {
		t.Fatalf("sensors must be named: %v", flow.Sensors)
	}
	if flow.Conflicted || flow.OpenSightings != 0 {
		t.Fatalf("both terminal is not a conflict: %+v", flow)
	}
}

func TestCorrelateDoesNotResolveDisagreement(t *testing.T) {
	// One sensor saw the session close, the other's run ended while it was open.
	// The platform reports the conflict instead of choosing.
	result := Correlate([]Sighting{
		sighting("sensor-a", "run-1", "Ca1", "192.0.2.10", "192.0.2.20", "http", SeenTerminal),
		sighting("sensor-b", "run-1", "Cb1", "192.0.2.10", "192.0.2.20", "http", SeenCumulative),
	})
	flow := result.Flows[0]
	if !flow.Conflicted {
		t.Fatalf("a disagreement about closure must be surfaced: %+v", flow)
	}
	if flow.OpenSightings != 1 {
		t.Fatalf("one sighting was left open: %d", flow.OpenSightings)
	}
}

func TestCorrelateKeepsSingleSensorSightingsVisible(t *testing.T) {
	// A flow only one sensor saw is still evidence. Suppressing it would read as
	// "no such flow" and promoting it would read as agreement that never happened.
	result := Correlate([]Sighting{
		sighting("sensor-a", "run-1", "Ca1", "192.0.2.10", "192.0.2.20", "http", SeenTerminal),
		sighting("sensor-a", "run-1", "Ca2", "192.0.2.30", "192.0.2.40", "dns", SeenFirst),
	})
	if result.SingleSensor != 2 || result.MultiSensor != 0 {
		t.Fatalf("two distinct one-sensor flows: %+v", result)
	}
	for _, flow := range result.Flows {
		if flow.SensorCount != 1 {
			t.Fatalf("a one-sensor flow must not claim correlation: %+v", flow)
		}
	}
}

func TestCorrelateExcludesRatherThanGuesses(t *testing.T) {
	// Each of these cannot be placed on a timeline or matched without assuming
	// the very thing correlation is supposed to establish.
	missingEndpoint := sighting("sensor-a", "run-1", "Ca1", "192.0.2.10", "", "http", SeenFirst)
	badWindow := sighting("sensor-a", "run-1", "Ca2", "192.0.2.30", "192.0.2.40", "http", SeenFirst)
	badWindow.WindowFrom = "yesterday"
	badState := sighting("sensor-a", "run-1", "Ca3", "192.0.2.50", "192.0.2.60", "http", "closed")
	badIdentity := sighting("sensor a", "run-1", "Ca4", "192.0.2.70", "192.0.2.80", "http", SeenFirst)
	good := sighting("sensor-a", "run-1", "Ca5", "192.0.2.90", "192.0.2.91", "http", SeenTerminal)
	result := Correlate([]Sighting{missingEndpoint, badWindow, badState, badIdentity, good})
	if len(result.Excluded) != 4 {
		t.Fatalf("every unusable sighting must be named: %v", result.Excluded)
	}
	if len(result.Flows) != 1 {
		t.Fatalf("only the usable sighting forms a flow: %v", result.Flows)
	}
	for _, exclusion := range result.Excluded {
		if exclusion.Reason == "" || exclusion.SightKey == "" {
			t.Fatalf("an exclusion must say what and why: %+v", exclusion)
		}
	}
}

func TestCorrelateReportsCrossDeploymentAndCoverage(t *testing.T) {
	other := sighting("sensor-c", "run-1", "Cc1", "192.0.2.10", "192.0.2.20", "http", SeenTerminal)
	other.Deployment = "prod-edge"
	result := Correlate([]Sighting{
		sighting("sensor-a", "run-1", "Ca1", "192.0.2.10", "192.0.2.20", "http", SeenTerminal),
		other,
	})
	if !result.CrossDeployment || len(result.Deployments) != 2 {
		t.Fatalf("a cross-deployment match must say so: %+v", result)
	}
	if len(result.Sensors) != 2 {
		t.Fatalf("coverage names exactly who contributed: %v", result.Sensors)
	}
	// An empty input is an empty answer, not an error and not coverage of zero
	// traffic.
	empty := Correlate(nil)
	if len(empty.Flows) != 0 || len(empty.Sensors) != 0 || empty.Excluded == nil {
		t.Fatalf("an empty answer must still be shaped: %+v", empty)
	}
}
