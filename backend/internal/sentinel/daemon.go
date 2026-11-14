package sentinel

import (
	"context"
	"errors"
	"os"
	"strconv"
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
	apply := func(cfg Config, sha string, raw []byte) error {
		if cfg.System.MaxMeasurements > MaxSampleMeasurements {
			return errors.New("sentinel_transport_measurement_limit")
		}
		schedules, closeCollectors, err := BuildSchedules(cfg)
		if err != nil {
			return err
		}
		if err := atomicPrivateWrite(identity.directory, "applied.yaml", raw, true); err != nil {
			closeCollectors()
			return err
		}
		stop()
		active = cfg
		hash = sha
		if len(schedules) > 0 {
			workerCtx, workerCancel := context.WithCancel(ctx)
			stopCollector = workerCancel
			collectorDone = make(chan struct{})
			done := collectorDone
			runner := Runner{Schedules: schedules, MaxConcurrent: 1, ConfigRevision: cfg.Revision, ConfigSHA256: sha, Sink: SinkFunc(func(ctx context.Context, sample Sample) error {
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
			go func() {
				defer close(done)
				defer closeCollectors()
				if err := runner.Run(workerCtx); err != nil {
					stopWith(err)
				}
			}()
		}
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
			report(RuntimeHealth{State: state, Code: code, ObservedAt: time.Now().UTC(), Queue: q.Stats(), AppliedRevision: strconv.FormatUint(active.Revision, 10), DesiredRevision: desired})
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
		heartbeat, err := client.Heartbeat(ctx, HeartbeatRequest{ProtocolVersion: ProtocolVersion, ProducerID: q.ProducerID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: strconv.FormatUint(active.Revision, 10), AppliedConfigSHA256: hash, Queue: q.Stats()})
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
	return yaml.Marshal(cfg)
}

// Hostname remains a reported claim, not enrollment authorization.
func Hostname() (string, error) { return os.Hostname() }
