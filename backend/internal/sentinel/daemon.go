package sentinel

import (
	"context"
	"errors"
	"noc.local/platform/internal/logcollector"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

type RuntimeHealth struct {
	State           string     `json:"state"`
	Code            string     `json:"code,omitempty"`
	ObservedAt      time.Time  `json:"observed_at"`
	Queue           QueueStats `json:"queue"`
	AppliedRevision string     `json:"applied_revision"`
	DesiredRevision string     `json:"desired_revision,omitempty"`
	Logs            *LogHealth `json:"logs,omitempty"`
}

// RunEnrolled keeps collection, durable enqueue and delivery separate. Network
// failures retain the oldest sample and continue bounded collection until the
// queue fills. Local integrity failures stop collection and preserve evidence.
func RunEnrolled(ctx context.Context, local Config, report func(RuntimeHealth)) error {
	if err := local.Validate(); err != nil {
		return err
	}
	if local.ControlPlane == nil {
		return errors.New("sentinel_enrolled_configuration_required")
	}
	identity, err := LoadIdentity(*local.ControlPlane)
	if err != nil {
		return err
	}
	defer identity.Close()
	q, err := OpenOutbox(*local.Queue, identity.Enrollment.AgentID, identity.CertificateSHA256)
	if err != nil {
		return err
	}
	defer q.Close()
	client, err := NewClient(*local.ControlPlane, identity)
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	fatal := make(chan error, 1)
	stopWith := func(err error) {
		select {
		case fatal <- err:
		default:
		}
		cancel()
	}
	var active Config
	var hash string
	desired := ""
	var stopCollector context.CancelFunc
	var collectorDone chan struct{}
	stop := func() {
		if stopCollector != nil {
			stopCollector()
			<-collectorDone
			stopCollector = nil
		}
	}
	defer stop()
	var logMu sync.Mutex
	var logHealth *LogHealth
	snapshotLogs := func() *LogHealth {
		logMu.Lock()
		defer logMu.Unlock()
		if logHealth == nil {
			return nil
		}
		copy := *logHealth
		copy.InputStates = map[string]string{}
		for id, state := range logHealth.InputStates {
			copy.InputStates[id] = state
		}
		return &copy
	}
	prepareLogs := func(cfg Config, sha string) (*logcollector.Prepared, error) {
		if cfg.Logs == nil || !cfg.Logs.Enabled {
			return nil, nil
		}
		lc, err := nativeLogConfig(cfg, local.LogQueue, identity, sha)
		if err != nil {
			return nil, err
		}
		return logcollector.Prepare(lc)
	}
	start := func(schedules []Schedule, closeCollectors func() error, logs *logcollector.Prepared) {
		workerCtx, workerCancel := context.WithCancel(ctx)
		stopCollector = workerCancel
		collectorDone = make(chan struct{})
		done := collectorDone
		var workers sync.WaitGroup
		if len(schedules) > 0 {
			runner := Runner{Schedules: schedules, MaxConcurrent: 1, ConfigRevision: active.Revision, ConfigSHA256: hash, Sink: SinkFunc(func(ctx context.Context, sample Sample) error {
				if !identity.Current() {
					err := errors.New("sentinel_identity_expired")
					stopWith(err)
					return err
				}
				err := q.Publish(ctx, sample)
				if errors.Is(err, ErrQueueIntegrity) {
					stopWith(err)
				}
				return err
			})}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer closeCollectors()
				if err := runner.Run(workerCtx); err != nil {
					stopWith(err)
				}
			}()
		} else {
			closeCollectors()
		}
		if logs != nil {
			logMu.Lock()
			logHealth = &LogHealth{ObservedAt: time.Now().UTC(), State: "starting", Queue: QueueStats{MaxBytes: local.LogQueue.MaxBytes, MaxEvents: local.LogQueue.MaxEvents, State: "ready"}, InputStates: map[string]string{}}
			logMu.Unlock()
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer logs.Close()
				err := logs.Run(workerCtx, func(ctx context.Context, store *logcollector.Store) (int, error) {
					if !identity.Current() {
						err := errors.New("sentinel_identity_expired")
						stopWith(err)
						return 0, err
					}
					count, err := client.DeliverLogs(ctx, store)
					if errors.Is(err, logcollector.ErrIntegrity) {
						stopWith(err)
					}
					return count, err
				}, func(status logcollector.Status) {
					at, _ := time.Parse(time.RFC3339Nano, status.At)
					queueState := "ready"
					if status.Buffer.QueuedEvents >= status.Buffer.MaxEvents || status.Buffer.QueuedBytes >= status.Buffer.MaxBytes {
						queueState = "capacity"
					}
					states := map[string]string{}
					for _, f := range active.Logs.Files {
						states[f.ID] = "available"
					}
					for _, j := range active.Logs.Journals {
						states[j.ID] = "available"
					}
					for id, code := range status.InputErrors {
						if code == logcollector.ErrCapacity.Error() {
							queueState = "capacity"
						}
						states[id] = "input_unavailable"
					}
					logMu.Lock()
					logHealth = &LogHealth{ObservedAt: at, State: status.DeliveryState, Queue: QueueStats{Events: status.Buffer.QueuedEvents, Bytes: status.Buffer.QueuedBytes, MaxEvents: status.Buffer.MaxEvents, MaxBytes: status.Buffer.MaxBytes, State: queueState}, Captured: status.CapturedThisProcess, Acknowledged: status.AcknowledgedThisProcess, InputStates: states}
					if logHealth.State == "unknown" {
						logHealth.State = "starting"
					}
					logMu.Unlock()
				})
				if err != nil {
					stopWith(err)
				}
			}()
		} else {
			logMu.Lock()
			if logHealth != nil {
				logHealth.State = "disabled"
				logHealth.ObservedAt = time.Now().UTC()
				logHealth.InputStates = map[string]string{}
			}
			logMu.Unlock()
		}
		go func() { workers.Wait(); close(done) }()
	}
	restoreActive := func() {
		if active.Revision == 0 {
			return
		}
		schedules, closeCollectors, err := BuildSchedules(active)
		if err != nil {
			stopWith(err)
			return
		}
		logs, err := prepareLogs(active, hash)
		if err != nil {
			closeCollectors()
			stopWith(err)
			return
		}
		start(schedules, closeCollectors, logs)
	}
	apply := func(cfg Config, sha string, raw []byte) error {
		if err := ValidateLogScopeEvolution(active, cfg); err != nil {
			return err
		}
		if cfg.System.MaxMeasurements > MaxSampleMeasurements {
			return errors.New("sentinel_transport_measurement_limit")
		}
		if cfg.Logs != nil && cfg.Logs.Enabled && local.LogQueue == nil {
			return errors.New("sentinel_log_queue_required")
		}
		schedules, closeCollectors, err := BuildSchedules(cfg)
		if err != nil {
			return err
		}
		stop()
		logs, err := prepareLogs(cfg, sha)
		if err != nil {
			closeCollectors()
			restoreActive()
			return err
		}
		if err = atomicPrivateWrite(identity.directory, "applied.yaml", raw, true); err != nil {
			closeCollectors()
			if logs != nil {
				logs.Close()
			}
			restoreActive()
			return err
		}
		active, hash = cfg, sha
		start(schedules, closeCollectors, logs)
		return nil
	}
	// A persisted applied revision permits disconnected restart. An initial
	// enrollment needs a verified central config before operational collection.
	raw, err := readPrivateAt(identity.directory, "applied.yaml", MaxConfigBytes)
	if err == nil {
		cfg, sha, err := ParseManagedConfig(raw)
		if err != nil {
			return err
		}
		if err = apply(cfg, sha, raw); err != nil {
			return err
		}
	} else if !errors.Is(err, syscall.ENOENT) {
		return err
	} else {
		response, cfg, err := client.Configuration(ctx)
		if err != nil {
			return err
		}
		desired = response.Revision
		if err = apply(cfg, response.SHA256, []byte(response.ConfigurationYAML)); err != nil {
			return err
		}
		_ = client.AcknowledgeConfiguration(ctx, ConfigurationAck{Revision: response.Revision, SHA256: response.SHA256, State: "applied"})
	}
	updateHealth := func(state, code string) {
		if report != nil {
			report(RuntimeHealth{State: state, Code: code, ObservedAt: time.Now().UTC(), Queue: q.Stats(), AppliedRevision: strconv.FormatUint(active.Revision, 10), DesiredRevision: desired, Logs: snapshotLogs()})
		}
	}
	deliveryDone := make(chan struct{})
	go func() {
		defer close(deliveryDone)
		delay := time.Second
		for ctx.Err() == nil {
			pending, err := q.Next()
			if err != nil {
				stopWith(err)
				return
			}
			if pending == nil {
				if !scheduledWait(ctx, time.Second) {
					return
				}
				continue
			}
			receipt, err := client.Send(ctx, pending)
			if err == nil {
				if err = q.Acknowledge(pending, receipt); err != nil {
					stopWith(err)
					return
				}
				delay = time.Second
				continue
			}
			if !scheduledWait(ctx, delay+initialJitter(delay)) {
				return
			}
			delay = min(time.Minute, delay*2)
		}
	}()
	defer func() { cancel(); <-deliveryDone }()
	for ctx.Err() == nil {
		if !identity.Current() {
			return errors.New("sentinel_identity_expired")
		}
		heartbeat, err := client.Heartbeat(ctx, HeartbeatRequest{ProtocolVersion: ProtocolVersion, ProducerID: q.ProducerID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: strconv.FormatUint(active.Revision, 10), AppliedConfigSHA256: hash, Queue: q.Stats(), Logs: snapshotLogs()})
		if err != nil {
			updateHealth("disconnected", "heartbeat_unconfirmed")
		} else {
			desired = heartbeat.DesiredConfigRevision
			if heartbeat.DesiredConfigRevision != strconv.FormatUint(active.Revision, 10) || heartbeat.DesiredConfigSHA256 != hash {
				response, cfg, err := client.Configuration(ctx)
				if err == nil {
					if cfg.Revision <= active.Revision {
						err = errors.New("sentinel_configuration_revision_not_increasing")
					} else {
						err = apply(cfg, response.SHA256, []byte(response.ConfigurationYAML))
					}
				}
				if err != nil {
					if errors.Is(err, ErrQueueIntegrity) {
						return err
					}
					updateHealth("configuration_unapplied", "configuration_validation_or_activation_failed")
				} else {
					if err = client.AcknowledgeConfiguration(ctx, ConfigurationAck{Revision: strconv.FormatUint(active.Revision, 10), SHA256: hash, State: "applied"}); err != nil {
						updateHealth("configuration_ack_pending", "configuration_ack_unconfirmed")
					}
				}
			} else {
				if err = client.AcknowledgeConfiguration(ctx, ConfigurationAck{Revision: strconv.FormatUint(active.Revision, 10), SHA256: hash, State: "applied"}); err != nil {
					updateHealth("configuration_ack_pending", "configuration_ack_unconfirmed")
				} else {
					updateHealth("connected", "")
				}
			}
		}
		if !scheduledWait(ctx, 30*time.Second+initialJitter(30*time.Second)) {
			break
		}
	}
	select {
	case err := <-fatal:
		return err
	default:
		return nil
	}
}

// ManagedYAML is useful for operator export; security-local config is excluded.
func ManagedYAML(cfg Config) ([]byte, error) {
	cfg.ControlPlane = nil
	cfg.Queue = nil
	cfg.LogQueue = nil
	return yaml.Marshal(cfg)
}

// Hostname remains a reported claim, not enrollment authorization.
func Hostname() (string, error) { return os.Hostname() }
