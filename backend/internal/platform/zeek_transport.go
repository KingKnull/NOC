package platform

// TEL-024 M3: signed sensor transport (ADR-045).
//
// A Zeek sensor runs unattended on a network segment. It has no engineer session,
// no cookie and no CSRF token, and giving it an operator credential would be far
// worse than the problem it solves. So sensor evidence arrives the way the
// osquery agent's does: over TLS 1.3, authenticated by a signature the platform
// can check against an enrolled public key, with a contiguous sequence and a
// single-use nonce.
//
// Two things are deliberately different from the operator routes:
//
//  1. The signature's "pack" fields carry the sensor's deployment and its
//     script-set revision and hash. That is what a sensor must not be able to
//     change about itself mid-run, so that is what it signs.
//  2. A capture is retained together with any in-progress observation it brings,
//     in one transaction. A run without its first observation would be a receipt
//     for evidence the platform never stored.

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/zeekintel"
)

// zeekSensorCapture is the signed payload of one sensor submission: the run
// receipt plus the observation the sensor had at that moment.
type zeekSensorCapture struct {
	Run         zeekintel.RunProposal `json:"run"`
	Observation zeekintel.Observation `json:"observation"`
}

func (c zeekSensorCapture) Validate() error {
	if err := c.Run.Validate(); err != nil {
		return err
	}
	if err := c.Observation.Validate(); err != nil {
		return err
	}
	// The observation must belong to exactly the run it travels with. Otherwise
	// the signature would cover a receipt while the sessions belonged to another
	// capture entirely.
	if c.Observation.SensorKey != c.Run.SensorKey || c.Observation.RunKey != c.Run.RunKey {
		return zeekintel.ErrTransport
	}
	if c.Observation.WindowFrom != c.Run.WindowFrom || c.Observation.WindowTo != c.Run.WindowTo {
		return zeekintel.ErrTransport
	}
	return nil
}

func (s *Server) registerZeekTransportRoutes() {
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/zeek/sensor-keys", s.zeekSensorKeyCreate)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/zeek/sensor-keys/{id}/retire", s.zeekSensorKeyRetire)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/sensor-keys", s.zeekSensorKeys)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/zeek/sensor-submissions", s.zeekSensorSubmissions)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/zeek/sensor-submissions", s.zeekSensorSubmit)
}

func zeekTransportFailure(w http.ResponseWriter, err error) {
	// Every proof failure is one error: distinguishing "wrong signature" from
	// "unknown key" would turn the route into an oracle for enrolled identities.
	if errors.Is(err, agentproof.ErrProof) || errors.Is(err, zeekintel.ErrTransport) {
		problem(w, 400, "invalid_zeek_sensor_transport", "The submitted sensor evidence could not be authenticated.")
		return
	}
	zeekFailure(w, err)
}

func (s *Server) zeekSensorKeyCreate(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body zeekintel.KeyProposal
	if err := decode(r, &body); err != nil || body.Validate() != nil {
		zeekTransportFailure(w, zeekintel.ErrTransport)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(body.PublicKey))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		zeekTransportFailure(w, zeekintel.ErrTransport)
		return
	}
	public := body.PublicKey
	fingerprint := agentproof.Fingerprint(ed25519.PublicKey(raw))
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		zeekTransportFailure(w, zeekintel.ErrInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			row, err := t.discoveryGet(r.Context(), "zeek_sensor_keys", Str(cached, "id"))
			if err != nil {
				return err
			}
			result = Clone(row)
			return nil
		}
		// A key never creates a sensor: enrollment is deliberate and comes first.
		sensor, err := t.zeekSensorByKey(r.Context(), body.SensorKey)
		if err != nil {
			return err
		}
		if sensor == nil || Str(sensor, "state") != "enrolled" {
			return zeekintel.ErrTransport
		}
		keys, err := t.discoveryRows(r.Context(), "zeek_sensor_keys")
		if err != nil {
			return err
		}
		for _, candidate := range keys {
			// One public key authorizes exactly one sensor, and a key id is never
			// rebound to a different key.
			if Str(candidate, "key_id") == body.KeyID || Str(candidate, "fingerprint") == fingerprint {
				return zeekintel.ErrTransport
			}
		}
		row := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "zeek_sensor_key",
			"sensor_key": body.SensorKey, "key_id": body.KeyID,
			"public_key": public, "fingerprint": fingerprint, "algorithm": "ed25519",
			"state": zeekintel.KeyEnrolled, "reason": body.Reason, "created_by": p.ID,
		})
		if err = t.discoveryPut(r.Context(), "zeek_sensor_keys", row, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "zeek_sensor_key.enrolled", Str(row, "id"), Object{
			"sensor_key": body.SensorKey, "key_id": body.KeyID, "fingerprint": fingerprint,
			"reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "zeek_sensor_keys", Str(row, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": row["id"]}); err != nil {
			return err
		}
		result = Clone(row)
		return nil
	})
	if err != nil {
		zeekTransportFailure(w, err)
		return
	}
	respond(w, 201, result)
}

func (s *Server) zeekSensorKeyRetire(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Reason) == "" ||
		len(body.Reason) > 4000 || strings.ContainsAny(body.Reason, "\x00\r\n") {
		zeekTransportFailure(w, zeekintel.ErrInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "engineer"); err != nil {
			return err
		}
		row, err := t.discoveryGet(r.Context(), "zeek_sensor_keys", r.PathValue("id"))
		if err != nil {
			return err
		}
		// Retirement is terminal: a retired key cannot be re-enrolled, because
		// that would let a revoked sensor resume an old sequence.
		if Str(row, "state") == zeekintel.KeyRetired {
			return zeekintel.ErrTransport
		}
		row["state"] = zeekintel.KeyRetired
		row["reason"] = body.Reason
		if err = t.discoveryPut(r.Context(), "zeek_sensor_keys", row, Num(row, "version")); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "zeek_sensor_key.retired", Str(row, "id"), Object{
			"sensor_key": Str(row, "sensor_key"), "key_id": Str(row, "key_id"), "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "zeek_sensor_keys", Str(row, "id"), ""); err != nil {
			return err
		}
		result = Clone(row)
		return nil
	})
	if err != nil {
		zeekTransportFailure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) zeekSensorKeys(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var items []Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "zeek_sensor_keys")
		if err != nil {
			return err
		}
		wanted := r.URL.Query().Get("sensor_key")
		for _, row := range rows {
			if wanted != "" && Str(row, "sensor_key") != wanted {
				continue
			}
			items = append(items, zeekSensorKeyPublic(row))
		}
		sort.Slice(items, func(i, j int) bool { return Str(items[i], "key_id") < Str(items[j], "key_id") })
		return nil
	})
	if err != nil {
		zeekTransportFailure(w, err)
		return
	}
	if items == nil {
		items = []Object{}
	}
	respond(w, 200, Object{"items": items, "count": len(items)})
}

// zeekSensorKeyPublic never returns the public key itself: listing a key is not
// an operation that needs it, and returning it would put every enrolled identity
// in one response.
func zeekSensorKeyPublic(row Object) Object {
	return Object{"id": row["id"], "sensor_key": row["sensor_key"], "key_id": row["key_id"],
		"fingerprint": row["fingerprint"], "algorithm": row["algorithm"], "state": row["state"],
		"reason": row["reason"], "created_at": row["created_at"], "version": row["version"]}
}

// zeekSensorSubmit accepts one signed capture from a sensor.
//
// Authentication is the signature, not a session. The route requires TLS 1.3 at
// the edge and then resolves its own authority from the envelope, so a headless
// sensor needs no credential of the engineer kind and cannot be given one.
func (s *Server) zeekSensorSubmit(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.PathValue("ws")
	if !validID.MatchString(workspaceID) {
		problem(w, 404, "not_found", "The workspace is unavailable.")
		return
	}
	// A signature proves authorship, not secrecy: an unencrypted channel cannot
	// carry a capture, so this is refused before any proof is evaluated.
	if r.TLS == nil || r.TLS.Version < tls.VersionTLS13 {
		problem(w, 403, "insecure_transport", "Sensor submissions require TLS 1.3 or newer.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, agentproof.MaxEnvelopeBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > agentproof.MaxEnvelopeBytes {
		zeekTransportFailure(w, agentproof.ErrProof)
		return
	}
	idempotency := r.Header.Get("Idempotency-Key")
	if idempotency == "" || len(idempotency) > 128 {
		zeekTransportFailure(w, zeekintel.ErrInput)
		return
	}
	hash := HashToken(string(raw))
	var result Object
	err = s.Store.With(r.Context(), workspaceID, func(t *Tx) error {
		cached, found, err := t.CachedMutation(r.Context(), workspaceID, r.URL.Path, idempotency, hash)
		if err != nil {
			return err
		}
		if found {
			run, err := t.discoveryGet(r.Context(), "zeek_runs", Str(cached, "id"))
			if err != nil {
				return err
			}
			result = Clone(run)
			return nil
		}
		// The envelope names its own sensor and key; resolving them from the
		// signed bytes is what makes the binding mean anything.
		envelope, err := agentproof.PeekEnvelope(agentproof.DomainZeek, raw)
		if err != nil {
			return agentproof.ErrProof
		}
		keyRow, sensor, err := t.zeekSensorKey(r.Context(), envelope.HostKey, envelope.KeyID)
		if err != nil {
			return err
		}
		public, ok := keyRow.PublicKeyBytes()
		if !ok {
			return agentproof.ErrProof
		}
		seen, err := t.zeekNonceSeen(r.Context(), envelope.Nonce)
		if err != nil {
			return err
		}
		last := t.zeekLastSequence(r.Context(), envelope.HostKey, envelope.KeyID)
		verified, err := agentproof.Verify(agentproof.DomainZeek, raw, agentproof.Key{
			HostKey: envelope.HostKey, KeyID: envelope.KeyID, Public: public, LastSequence: last}, t.now, seen)
		if err != nil {
			return err
		}
		// A gap is a lost submission and has to stay visible, so it is refused
		// until the missing sequence is resolved rather than skipped.
		if verified.Sequence != last+1 {
			return agentproof.ErrProof
		}
		// The signed deployment and script revision must be exactly the enrolled
		// sensor's. Otherwise a sensor could sign one script set and report a
		// capture produced by another.
		if Str(sensor, "deployment") != verified.PackID {
			return agentproof.ErrProof
		}
		scriptHash := Str(sensor, "script_hash")
		if verified.PackHash != scriptHash || verified.PackRevision != zeekintel.ScriptSetRevision(scriptHash) {
			return agentproof.ErrProof
		}
		var capture zeekSensorCapture
		if err := decodeBytes(verified.Payload, &capture); err != nil || capture.Validate() != nil {
			return zeekintel.ErrTransport
		}
		if capture.Run.SensorKey != Str(sensor, "sensor_key") || capture.Run.Deployment != verified.PackID {
			return agentproof.ErrProof
		}
		if capture.Run.ScriptHash != scriptHash || capture.Run.EngineVersion != Str(sensor, "engine_version") {
			return agentproof.ErrProof
		}
		// Declared visibility only: a sensor cannot widen what it was approved to
		// see as part of a capture.
		declared := map[string]bool{}
		if paths, ok := sensor["paths"].([]any); ok {
			for _, path := range paths {
				if text, ok := path.(string); ok {
					declared[text] = true
				}
			}
		}
		for _, path := range capture.Run.Paths {
			if !declared[path] {
				return zeekintel.ErrTransport
			}
		}
		run, err := t.zeekStoreRun(r.Context(), sensor, capture.Run, Str(sensor, "sensor_key"))
		if err != nil {
			return err
		}
		// The observation travels with its run in the same transaction: a receipt
		// for a run whose sessions were never stored would be evidence of nothing.
		if err = t.zeekStoreObservation(r.Context(), sensor, run, capture.Observation); err != nil {
			return err
		}
		receipt := NewObject(t.now, Object{
			"schema_version": 1, "record_type": "zeek_sensor_receipt",
			"sensor_key": verified.HostKey, "key_id": verified.KeyID,
			"sequence": verified.Sequence, "nonce": verified.Nonce,
			"deployment": verified.PackID, "script_revision": verified.PackRevision,
			"script_hash": verified.PackHash, "envelope_sha256": verified.EnvelopeHash,
			"issued_at": verified.IssuedAt, "accepted_at": Stamp(t.now), "run_id": Str(run, "id"),
		})
		if err = t.discoveryPut(r.Context(), "zeek_sensor_receipts", receipt, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), "zeek-sensor:"+verified.HostKey, "zeek_sensor.submission_accepted",
			Str(run, "id"), Object{"sensor_key": verified.HostKey, "key_id": verified.KeyID,
				"sequence": verified.Sequence, "envelope_sha256": verified.EnvelopeHash,
				"run_key": capture.Run.RunKey, "epoch": capture.Observation.Epoch}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "zeek_runs", Str(run, "id"), ""); err != nil {
			return err
		}
		if err = t.CacheMutation(r.Context(), workspaceID, r.URL.Path, idempotency, hash,
			Object{"id": run["id"]}); err != nil {
			return err
		}
		result = Clone(run)
		return nil
	})
	if err != nil {
		zeekTransportFailure(w, err)
		return
	}
	respond(w, 201, result)
}

// zeekSensorSubmissions reports the accepted sensor stream: what arrived, in what
// order, and where a sequence is missing. A gap is never hidden.
func (s *Server) zeekSensorSubmissions(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var items []Object
	streams := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "zeek_sensor_receipts")
		if err != nil {
			return err
		}
		wanted := r.URL.Query().Get("sensor_key")
		type stream struct {
			key     string
			highest int64
			seen    []int64
		}
		byKey := map[string]*stream{}
		for _, row := range rows {
			if wanted != "" && Str(row, "sensor_key") != wanted {
				continue
			}
			items = append(items, Object{"id": row["id"], "sensor_key": row["sensor_key"],
				"key_id": row["key_id"], "sequence": row["sequence"], "nonce": row["nonce"],
				"deployment": row["deployment"], "script_hash": row["script_hash"],
				"envelope_sha256": row["envelope_sha256"], "accepted_at": row["accepted_at"],
				"run_id": row["run_id"]})
			name := Str(row, "sensor_key") + "/" + Str(row, "key_id")
			entry, ok := byKey[name]
			if !ok {
				entry = &stream{key: name}
				byKey[name] = entry
			}
			sequence := Num(row, "sequence")
			if sequence > entry.highest {
				entry.highest = sequence
			}
			entry.seen = append(entry.seen, sequence)
		}
		names := make([]string, 0, len(byKey))
		for name := range byKey {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			entry := byKey[name]
			sort.Slice(entry.seen, func(i, j int) bool { return entry.seen[i] < entry.seen[j] })
			missing := []any{}
			for want := int64(1); want <= entry.highest; want++ {
				foundAt := false
				for _, have := range entry.seen {
					if have == want {
						foundAt = true
						break
					}
				}
				if !foundAt {
					missing = append(missing, want)
				}
			}
			streams = append(streams, Object{"stream": entry.key, "accepted": len(entry.seen),
				"highest_sequence": entry.highest, "missing_sequences": missing})
		}
		return nil
	})
	if err != nil {
		zeekTransportFailure(w, err)
		return
	}
	if items == nil {
		items = []Object{}
	}
	respond(w, 200, Object{"items": items, "count": len(items), "streams": streams})
}

// zeekSensorByKey resolves one enrolled sensor by its stable key.
func (t *Tx) zeekSensorByKey(ctx context.Context, sensorKey string) (Object, error) {
	rows, err := t.discoveryRows(ctx, "zeek_sensors")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if Str(row, "sensor_key") == sensorKey {
			return row, nil
		}
	}
	return nil, nil
}

// zeekSensorKey resolves one enrolled key and the sensor it authorizes.
func (t *Tx) zeekSensorKey(ctx context.Context, sensorKey, keyID string) (agentproof.Enrollment, Object, error) {
	keys, err := t.discoveryRows(ctx, "zeek_sensor_keys")
	if err != nil {
		return agentproof.Enrollment{}, nil, err
	}
	var found agentproof.Enrollment
	for _, candidate := range keys {
		if Str(candidate, "sensor_key") != sensorKey || Str(candidate, "key_id") != keyID {
			continue
		}
		if Str(candidate, "state") != zeekintel.KeyEnrolled {
			return agentproof.Enrollment{}, nil, agentproof.ErrProof
		}
		found = agentproof.Enrollment{HostKey: Str(candidate, "sensor_key"), KeyID: Str(candidate, "key_id"),
			PublicKey: Str(candidate, "public_key"), Fingerprint: Str(candidate, "fingerprint"),
			State: Str(candidate, "state"), Reason: Str(candidate, "reason")}
		break
	}
	if found.HostKey == "" {
		return agentproof.Enrollment{}, nil, agentproof.ErrProof
	}
	sensor, err := t.zeekSensorByKey(ctx, sensorKey)
	if err != nil {
		return agentproof.Enrollment{}, nil, err
	}
	// A revoked sensor cannot submit through a key that outlived it.
	if sensor == nil || Str(sensor, "state") != "enrolled" {
		return agentproof.Enrollment{}, nil, agentproof.ErrProof
	}
	return found, sensor, nil
}

func (t *Tx) zeekNonceSeen(ctx context.Context, nonce string) (bool, error) {
	rows, err := t.discoveryRows(ctx, "zeek_sensor_receipts")
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if Str(row, "nonce") == nonce {
			return true, nil
		}
	}
	return false, nil
}

func (t *Tx) zeekLastSequence(ctx context.Context, sensorKey, keyID string) int64 {
	rows, err := t.discoveryRows(ctx, "zeek_sensor_receipts")
	if err != nil {
		return 0
	}
	var last int64
	for _, row := range rows {
		if Str(row, "sensor_key") != sensorKey || Str(row, "key_id") != keyID {
			continue
		}
		if sequence := Num(row, "sequence"); sequence > last {
			last = sequence
		}
	}
	return last
}

// zeekCorrelation answers what the platform actually observed, across the
// sensors that reported, for one deployment and capture window.
//
// It is a read over retained evidence only. It never widens a window, never
// assumes a sensor saw what it did not report, and returns every sighting it had
// to exclude with a reason rather than silently dropping it.
func (s *Server) zeekCorrelation(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	query := r.URL.Query()
	deployment := query.Get("deployment")
	from := query.Get("window_from")
	to := query.Get("window_to")
	if from != "" || to != "" {
		// A partial window would silently correlate a different question than the
		// one asked, so both bounds are required together or neither is used.
		if from == "" || to == "" {
			zeekFailure(w, zeekintel.ErrInput)
			return
		}
		fromAt, fromErr := time.Parse(time.RFC3339, from)
		toAt, toErr := time.Parse(time.RFC3339, to)
		if fromErr != nil || toErr != nil || !toAt.After(fromAt) || toAt.Sub(fromAt) > zeekintel.MaxWindow {
			zeekFailure(w, zeekintel.ErrInput)
			return
		}
	}
	var result zeekintel.Correlation
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		runs, err := t.discoveryRows(r.Context(), "zeek_runs")
		if err != nil {
			return err
		}
		// Only runs inside the requested window and deployment contribute, so a
		// correlation cannot quietly include evidence from a different segment or
		// a different hour.
		// Deployment is a property of the run, never of an observation: an
		// observation row carries no deployment of its own, so reading it from
		// there would silently produce empty deployments and exclude everything.
		eligible := map[string]string{}
		for _, run := range runs {
			if deployment != "" && Str(run, "deployment") != deployment {
				continue
			}
			if from != "" {
				// A run must overlap the requested window: entirely outside it, the
				// run describes a different observation period.
				if Str(run, "window_to") <= from || Str(run, "window_from") >= to {
					continue
				}
			}
			eligible[Str(run, "sensor_key")+"/"+Str(run, "run_key")] = Str(run, "deployment")
		}
		observations, err := t.discoveryRows(r.Context(), "zeek_observations")
		if err != nil {
			return err
		}
		sightings := []zeekintel.Sighting{}
		for _, row := range observations {
			name := Str(row, "sensor_key") + "/" + Str(row, "run_key")
			runDeployment, eligibleRun := eligible[name]
			if !eligibleRun {
				continue
			}
			observation := zeekObservationPublic(row)
			// A truncated observation is excluded rather than correlated: its
			// session list is known to be incomplete, so counting it would
			// understate how many sensors saw a flow.
			if observation.Truncated {
				continue
			}
			seen := map[string]zeekintel.Session{}
			order := []string{}
			for _, session := range observation.Sessions {
				if _, ok := seen[session.UID]; !ok {
					order = append(order, session.UID)
				}
				// The last report of a UID inside one observation wins; an epoch is
				// a statement at one moment, so the later entry is the later view.
				seen[session.UID] = session
			}
			for _, uid := range order {
				session := seen[uid]
				sightings = append(sightings, zeekintel.Sighting{
					Deployment: runDeployment, SensorKey: observation.SensorKey,
					RunKey: observation.RunKey, UID: session.UID, Origin: session.Origin,
					Respond: session.Respond, Service: session.Service,
					WindowFrom: observation.WindowFrom, WindowTo: observation.WindowTo,
					State: session.State,
				})
			}
		}
		result = zeekintel.Correlate(sightings)
		return nil
	})
	if err != nil {
		zeekTransportFailure(w, err)
		return
	}
	respond(w, 200, Object{
		"deployment": result.Deployments, "sensors": anySlice(result.Sensors),
		"flows": result.Flows, "multi_sensor": result.MultiSensor,
		"single_sensor": result.SingleSensor, "cross_deployment": result.CrossDeployment,
		"excluded": result.Excluded,
	})
}

func anySlice(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}
