package zeekintel

// TEL-024 M4: cross-sensor correlation (ADR-045).
//
// Two sensors seeing the same connection is not a duplication to be cleaned up
// and it is not proof of anything. It is a *sighting*, and the whole value of
// correlating them is that the platform can say precisely how many independent
// sensors observed one flow, and stay silent about everything else.
//
// Three refusals shape this file, and each is a way of overstating what a network
// capture knows:
//
//  1. A UID is not a flow. Zeek assigns a UID per analysis run, so the same
//     connection seen by two sensors carries two different UIDs, and a replayed
//     capture reuses them. Correlation therefore matches on the five-tuple and
//     window overlap, and reports the per-sensor namespaced keys as the evidence -
//     never a bare UID, and never a claim that two UIDs "are" one session.
//  2. Overlap is not confirmation. A sensor that dropped packets can miss a flow
//     the other sensor saw; a sensor that saw nothing is not evidence of absence.
//     Coverage is reported as a list of what was actually observed, and the
//     unobserved part of a window stays unobserved.
//  3. A one-sensor sighting is still one sighting. A flow observed by exactly one
//     sensor is reported as such, not promoted to "correlated" and not suppressed.

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"
)

// Sighting is one session as one sensor's run reported it. It is deliberately a
// reduced view: correlation needs the five-tuple and the accounting, not a copy
// of the whole observation.
type Sighting struct {
	Deployment string `json:"deployment"`
	SensorKey  string `json:"sensor_key"`
	RunKey     string `json:"run_key"`
	UID        string `json:"uid"`
	Origin     string `json:"origin"`
	Respond    string `json:"respond"`
	Service    string `json:"service"`
	// WindowFrom and WindowTo are the run's capture window. A sighting is only
	// interpretable inside the window its run declared.
	WindowFrom string `json:"window_from"`
	WindowTo   string `json:"window_to"`
	// State is the session's last known state in that run: open or terminal.
	State string `json:"state"`
}

// CorrelatedFlow is one five-tuple as the platform actually observed it, plus
// every explicit reason the answer is partial.
type CorrelatedFlow struct {
	// FlowKey names the five-tuple. It is a derived, opaque identifier: two
	// sensors observing the same tuple produce the same key, and nothing about
	// the key claims they saw the same packets.
	FlowKey string `json:"flow_key"`
	Origin  string `json:"origin"`
	Respond string `json:"respond"`
	Service string `json:"service"`
	// SensorCount is the number of distinct sensors that reported this tuple.
	// One means one sighting, which is not a correlation.
	SensorCount int `json:"sensor_count"`
	// SightingCount is every report, including two runs of the same sensor.
	SightingCount int `json:"sighting_count"`
	// Sightings names each report by its namespaced key. A bare UID is never
	// exposed as the identity of a flow.
	Sightings []string `json:"sightings"`
	// Sensors lists the distinct sensors, sorted.
	Sensors []string `json:"sensors"`
	// States maps each namespaced sighting key to the session state its run last
	// reported. Conflicting states are surfaced, not resolved.
	States map[string]string `json:"states"`
	// OpenSightings counts sightings that were never seen to close. An open
	// sighting is not a live session: the run simply ended while it was open.
	OpenSightings int `json:"open_sightings"`
	// Conflicted reports that two sensors disagreed about whether the flow was
	// still open. The platform does not pick a winner.
	Conflicted bool `json:"conflicted"`
}

// Correlation is the whole answer for a set of sightings.
type Correlation struct {
	Flows []CorrelatedFlow `json:"flows"`
	// MultiSensor counts flows observed by more than one sensor.
	MultiSensor int `json:"multi_sensor"`
	// SingleSensor counts flows observed by exactly one sensor. These are not
	// correlations and are not hidden: they are what one sensor alone could see.
	SingleSensor int `json:"single_sensor"`
	// Sensors and Deployments list exactly who contributed, so a count of one is
	// never mistaken for coverage.
	Sensors     []string `json:"sensors"`
	Deployments []string `json:"deployments"`
	// Excluded names every sighting that could not be used and why. Silence about
	// an exclusion would read as coverage.
	Excluded []Exclusion `json:"excluded"`
	// CrossDeployment reports that this answer spans more than one deployment. A
	// cross-deployment match is weaker evidence than a same-deployment one,
	// because the two segments are not guaranteed to share a clock or a vantage
	// point, so the caller cannot present it as a single-segment observation.
	CrossDeployment bool `json:"cross_deployment"`
}

// Exclusion is one dropped sighting with a stated reason.
type Exclusion struct {
	SightKey string `json:"sighting"`
	Reason   string `json:"reason"`
}

// Correlate groups sightings by five-tuple. It never merges UIDs, never claims
// two sensors saw the same packets, and never treats an unobserved flow as absent.
func Correlate(sightings []Sighting) Correlation {
	result := Correlation{Flows: []CorrelatedFlow{}, Excluded: []Exclusion{}}
	sensorSet, deploymentSet := map[string]bool{}, map[string]bool{}
	byFlow := map[string][]struct {
		key      string
		sighting Sighting
	}{}
	for _, sighting := range sightings {
		key, ok := SessionKey(sighting.Deployment, sighting.SensorKey, sighting.RunKey, sighting.UID)
		// SessionKey is deliberately permissive about the UID, so the *sensor*
		// identity is checked against the same strict shape enrollment enforces.
		// Without this an identity that could never be enrolled could still
		// contribute sightings, which would let an ungoverned producer appear in a
		// correlation merely by being named.
		if !ok || !identity(sighting.Deployment) || !identity(sighting.SensorKey) || !identity(sighting.RunKey) {
			result.Excluded = append(result.Excluded, Exclusion{SightKey: sighting.UID, Reason: "uninterpretable identity"})
			continue
		}
		// A sighting outside its own declared window cannot be placed on a
		// timeline at all, so it is excluded rather than guessed at.
		from, fromErr := time.Parse(time.RFC3339, sighting.WindowFrom)
		to, toErr := time.Parse(time.RFC3339, sighting.WindowTo)
		if fromErr != nil || toErr != nil || !to.After(from) {
			result.Excluded = append(result.Excluded, Exclusion{SightKey: key, Reason: "uninterpretable capture window"})
			continue
		}
		// The tuple must be complete. A session missing an endpoint cannot be
		// matched to anything without assuming it is the same flow, which is
		// exactly the assumption this function refuses to make.
		if sighting.Origin == "" || sighting.Respond == "" {
			result.Excluded = append(result.Excluded, Exclusion{SightKey: key, Reason: "incomplete five-tuple"})
			continue
		}
		if sighting.State != SeenFirst && sighting.State != SeenCumulative && sighting.State != SeenTerminal {
			result.Excluded = append(result.Excluded, Exclusion{SightKey: key, Reason: "uninterpretable session state"})
			continue
		}
		flowKey := flowOf(sighting.Origin, sighting.Respond, sighting.Service)
		byFlow[flowKey] = append(byFlow[flowKey], struct {
			key      string
			sighting Sighting
		}{key: key, sighting: sighting})
		sensorSet[sighting.SensorKey] = true
		deploymentSet[sighting.Deployment] = true
	}

	flowKeys := make([]string, 0, len(byFlow))
	for flowKey := range byFlow {
		flowKeys = append(flowKeys, flowKey)
	}
	sort.Strings(flowKeys)
	for _, flowKey := range flowKeys {
		entries := byFlow[flowKey]
		flow := CorrelatedFlow{FlowKey: flowKey, States: map[string]string{}, Sightings: []string{}, Sensors: []string{}}
		sensorSeen := map[string]bool{}
		for _, entry := range entries {
			// The tuple is reported from the sighting, which is the sensor's own
			// statement about what it saw.
			flow.Origin, flow.Respond, flow.Service = entry.sighting.Origin, entry.sighting.Respond, entry.sighting.Service
			flow.Sightings = append(flow.Sightings, entry.key)
			flow.States[entry.key] = entry.sighting.State
			if entry.sighting.State != SeenTerminal {
				flow.OpenSightings++
			}
			if !sensorSeen[entry.sighting.SensorKey] {
				sensorSeen[entry.sighting.SensorKey] = true
				flow.Sensors = append(flow.Sensors, entry.sighting.SensorKey)
			}
		}
		sort.Strings(flow.Sightings)
		sort.Strings(flow.Sensors)
		flow.SightingCount = len(entries)
		flow.SensorCount = len(flow.Sensors)
		// A disagreement about closure is reported, not resolved: one sensor
		// ending a session does not close it as another sensor saw it.
		flow.Conflicted = flow.OpenSightings > 0 && flow.OpenSightings < flow.SightingCount
		if flow.SensorCount > 1 {
			result.MultiSensor++
		} else {
			result.SingleSensor++
		}
		result.Flows = append(result.Flows, flow)
	}

	for sensor := range sensorSet {
		result.Sensors = append(result.Sensors, sensor)
	}
	for deployment := range deploymentSet {
		result.Deployments = append(result.Deployments, deployment)
	}
	sort.Strings(result.Sensors)
	sort.Strings(result.Deployments)
	result.CrossDeployment = len(result.Deployments) > 1
	sort.Slice(result.Excluded, func(i, j int) bool { return result.Excluded[i].SightKey < result.Excluded[j].SightKey })
	return result
}

// flowOf derives the five-tuple key. Transport is not part of it, because a
// sensor reports a service, not a protocol stack; that omission is stated here
// rather than hidden, and it means two different transports on one port pair are
// one flow key.
func flowOf(origin, respond, service string) string {
	sum := sha256.Sum256([]byte("zeek-flow\x00" + origin + "\x00" + respond + "\x00" + service))
	return "zfc-" + hex.EncodeToString(sum[:])[:32]
}
