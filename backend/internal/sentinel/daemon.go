package sentinel

import (
	"context"
	"errors"
	"noc.local/platform/internal/logcollector"
	"os"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

type RuntimeHealth struct {
	State           string          `json:"state"`
	Code            string          `json:"code,omitempty"`
	ObservedAt      time.Time       `json:"observed_at"`
	Queue           QueueStats      `json:"queue"`
	RecordsQueue    *QueueStats     `json:"records_queue,omitempty"`
	AppliedRevision string          `json:"applied_revision"`
	DesiredRevision string          `json:"desired_revision,omitempty"`
	Logs            *LogHealth      `json:"logs,omitempty"`
	Renewal         *RenewalHealth  `json:"renewal,omitempty"`
	Software        *SoftwareHealth `json:"software,omitempty"`
	FileIntegrity   *FIMHealth      `json:"file_integrity,omitempty"`
}

// RunEnrolled keeps collection, durable enqueue and delivery separate. Network
// failures retain each lane's head and continue bounded collection until the
// queue fills. Local integrity failures stop collection and preserve evidence.
func RunEnrolled(ctx context.Context, local Config, report func(RuntimeHealth)) (resultErr error) {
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
	client, err := NewClient(*local.ControlPlane, identity)
	if err != nil {
		return err
	}
	defer client.Close()
	if _, err = client.Renew(ctx, false); err != nil {
		return err
	}
	q, err := OpenOutboxWithHistory(*local.Queue, identity.Enrollment.AgentID, identity.CertificateSHA256, identity.History())
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, q.Close()) }()
	metricSender, err := newMetricDelivery(q, client.Send)
	if err != nil {
		return err
	}
	var records *RecordOutbox
	if local.RecordsQueue != nil {
		records, err = OpenRecordOutbox(*local.RecordsQueue, identity.Enrollment.AgentID, q.ProducerID(), identity.CertificateSHA256, identity.History())
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, records.Close()) }()
	}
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
	renewalState := "current"
	renewalPending := false
	var deliveryMu sync.Mutex
	pausedDelivery := false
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
	var softwareMu sync.Mutex
	var softwareHealth *SoftwareHealth
	var fimMu sync.Mutex
	var fimHealth *FIMHealth
	snapshotRecords := func() *QueueStats {
		if records == nil {
			return nil
		}
		stats := records.Stats()
		return &stats
	}
	snapshotFIM := func() *FIMHealth {
		fimMu.Lock()
		defer fimMu.Unlock()
		if fimHealth == nil {
			return nil
		}
		copy := *fimHealth
		if records != nil {
			copy.Queue = records.collectorStats()
		}
		return &copy
	}
	snapshotSoftware := func() *SoftwareHealth {
		softwareMu.Lock()
		defer softwareMu.Unlock()
		if softwareHealth == nil {
			return nil
		}
		copy := *softwareHealth
		if records != nil {
			copy.Queue = records.collectorStats()
		}
		return &copy
	}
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
		if active.FileIntegrity != nil && active.FileIntegrity.Enabled {
			fimMu.Lock()
			fimHealth = &FIMHealth{ObservedAt: time.Now().UTC(), State: "starting", PolicySHA256: active.FileIntegrity.ScopeSHA256(), Queue: records.collectorStats()}
			fimMu.Unlock()
			cfg, revision, sha := *active.FileIntegrity, active.Revision, hash
			workers.Add(1)
			go func() {
				defer workers.Done()
				if err := runFileIntegrity(workerCtx, cfg, revision, sha, records, func(h FIMHealth) { fimMu.Lock(); fimHealth = &h; fimMu.Unlock() }); err != nil {
					stopWith(err)
				}
			}()
		} else {
			fimMu.Lock()
			fimHealth = nil
			fimMu.Unlock()
		}
		if active.SoftwareInventory != nil && active.SoftwareInventory.Enabled {
			softwareMu.Lock()
			softwareHealth = &SoftwareHealth{ObservedAt: time.Now().UTC(), State: "starting", Queue: records.collectorStats()}
			softwareMu.Unlock()
			cfg, revision, sha := *active.SoftwareInventory, active.Revision, hash
			workers.Add(1)
			go func() {
				defer workers.Done()
				if err := runSoftwareInventory(workerCtx, cfg, revision, sha, records, func(h SoftwareHealth) { softwareMu.Lock(); softwareHealth = &h; softwareMu.Unlock() }); err != nil {
					stopWith(err)
				}
			}()
		} else {
			softwareMu.Lock()
			softwareHealth = nil
			softwareMu.Unlock()
		}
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
					if status.Buffer.State != "" {
						queueState = status.Buffer.State
					}
					if queueState == "ready" && (status.Buffer.QueuedEvents >= status.Buffer.MaxEvents || status.Buffer.QueuedBytes >= status.Buffer.MaxBytes) {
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
						if queueState == "ready" && code == logcollector.ErrCapacity.Error() {
							queueState = "capacity"
						}
						states[id] = "input_unavailable"
					}
					logMu.Lock()
					logHealth = &LogHealth{ObservedAt: at, State: status.DeliveryState, Queue: QueueStats{Events: status.Buffer.QueuedEvents, Bytes: status.Buffer.QueuedBytes, MaxEvents: status.Buffer.MaxEvents, MaxBytes: status.Buffer.MaxBytes, State: queueState}, Captured: status.CapturedThisProcess, Acknowledged: status.AcknowledgedThisProcess, InputStates: states, Accounting: status.Buffer.Accounting}
					if logHealth.State == "unknown" {
						logHealth.State = "starting"
					}
					logMu.Unlock()
				})
				err = errors.Join(err, logs.Close())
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
	var cachedRaw []byte
	apply := func(cfg Config, response ConfigurationResponse) error {
		sha := response.SHA256
		if err := ValidateFileIntegrityScope(cfg, local); err != nil {
			return err
		}
		if err := ValidateLogScopeEvolution(active, cfg); err != nil {
			return err
		}
		if cfg.System.MaxMeasurements > MaxSampleMeasurements {
			return errors.New("sentinel_transport_measurement_limit")
		}
		if cfg.Logs != nil && cfg.Logs.Enabled && local.LogQueue == nil {
			return errors.New("sentinel_log_queue_required")
		}
		if cfg.SoftwareInventory != nil && cfg.SoftwareInventory.Enabled && records == nil {
			return errors.New("sentinel_records_queue_required")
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
		if err = saveApprovedConfiguration(*local.ControlPlane, identity, response, cachedRaw); err != nil {
			closeCollectors()
			if logs != nil {
				logs.Close()
			}
			restoreActive()
			return errors.Join(ErrQueueIntegrity, err)
		}
		cachedRaw, err = readPrivateAt(identity.directory, "applied.yaml", MaxApprovedConfigurationBytes)
		if err != nil {
			closeCollectors()
			if logs != nil {
				logs.Close()
			}
			return errors.Join(ErrQueueIntegrity, err)
		}
		active, hash = cfg, sha
		start(schedules, closeCollectors, logs)
		return nil
	}
	// Signed cached artifacts permit disconnected restart. Unsigned legacy state
	// requires exact authenticated online adoption, never an offline fallback.
	cache, cfg, err := client.startupConfiguration(ctx)
	if err != nil {
		return err
	}
	cachedRaw = cache.raw
	if err = ValidateLogScopeEvolution(cache.prior, cfg); err != nil {
		return err
	}
	desired = cache.response.Revision
	if err = apply(cfg, cache.response); err != nil {
		return err
	}
	_ = client.AcknowledgeConfiguration(ctx, ConfigurationAck{Revision: cache.response.Revision, SHA256: cache.response.SHA256, State: "applied"})
	updateHealth := func(state, code string) {
		if report != nil {
			report(RuntimeHealth{State: state, Code: code, ObservedAt: time.Now().UTC(), Queue: q.Stats(), RecordsQueue: snapshotRecords(), AppliedRevision: strconv.FormatUint(active.Revision, 10), DesiredRevision: desired, Logs: snapshotLogs(), Software: snapshotSoftware(), FileIntegrity: snapshotFIM(), Renewal: &RenewalHealth{State: renewalState, Generation: identity.Generation(), CertificateExpiresAt: identity.Enrollment.ExpiresAt}})
		}
	}
	updateHealth("starting", "")
	deliveryDone := make(chan struct{})
	go func() {
		defer close(deliveryDone)
		recordDelay := time.Second
		var nextRecordAttempt time.Time
		// Typed failures have independent bounded backoff. Numeric progress must
		// neither amplify typed retries nor starve a healthy typed queue.
		deliverRecord := func() error {
			if records == nil || time.Now().Before(nextRecordAttempt) {
				return nil
			}
			_, err := client.DeliverRecord(ctx, records)
			if err != nil {
				nextRecordAttempt = time.Now().Add(recordDelay + initialJitter(recordDelay))
				recordDelay = min(time.Minute, recordDelay*2)
			} else {
				recordDelay, nextRecordAttempt = time.Second, time.Time{}
			}
			return err
		}
		for ctx.Err() == nil {
			deliveryMu.Lock()
			if pausedDelivery {
				deliveryMu.Unlock()
				if !scheduledWait(ctx, metricDeliveryIdleWait) {
					return
				}
				continue
			}
			attempted, err := metricSender.attempt(ctx)
			if err != nil {
				deliveryMu.Unlock()
				stopWith(err)
				return
			}
			if records != nil {
				recordErr := deliverRecord()
				if errors.Is(recordErr, ErrQueueIntegrity) {
					deliveryMu.Unlock()
					stopWith(recordErr)
					return
				}
			}
			deliveryMu.Unlock()
			wait := metricDeliveryIdleWait
			if attempted {
				wait = metricDeliveryPace
			}
			if !scheduledWait(ctx, wait) {
				return
			}
		}
	}()
	defer func() { cancel(); <-deliveryDone }()
	for ctx.Err() == nil {
		if renewalPending || identity.RenewalDue(time.Now().UTC()) {
			stop()
			deliveryMu.Lock()
			pausedDelivery = true
			_, renewErr := client.Renew(ctx, !renewalPending)
			if err := q.AdoptIdentity(identity); err != nil {
				deliveryMu.Unlock()
				return err
			}
			if records != nil {
				if err := records.Rebind(identity.CertificateSHA256, identity.History()); err != nil {
					deliveryMu.Unlock()
					return err
				}
			}
			if renewErr == nil {
				pausedDelivery = false
			}
			deliveryMu.Unlock()
			if renewErr != nil {
				if errors.Is(renewErr, ErrQueueIntegrity) {
					return renewErr
				}
				renewalPending, renewalState = true, "pending"
				updateHealth("renewal_pending", "certificate_transition_unconfirmed")
				if !scheduledWait(ctx, 30*time.Second+initialJitter(30*time.Second)) {
					break
				}
				continue
			}
			renewalPending, renewalState = false, "current"
			restoreActive()
		}
		if !identity.Current() {
			renewalState = "expired"
			updateHealth("identity_expired", "certificate_expired_backlog_retained")
			return errors.New("sentinel_identity_expired")
		}
		heartbeat, err := client.Heartbeat(ctx, HeartbeatRequest{ProtocolVersion: ProtocolVersion, ProducerID: q.ProducerID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: strconv.FormatUint(active.Revision, 10), AppliedConfigSHA256: hash, Queue: q.Stats(), RecordsQueue: snapshotRecords(), Logs: snapshotLogs(), Software: snapshotSoftware(), FileIntegrity: snapshotFIM(), Renewal: &RenewalHealth{State: renewalState, Generation: identity.Generation(), CertificateExpiresAt: identity.Enrollment.ExpiresAt}})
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
						err = apply(cfg, response)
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
					} else {
						updateHealth("connected", "")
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
	cfg.RecordsQueue = nil
	cfg.FileIntegrityPaths = nil
	return yaml.Marshal(cfg)
}

// Hostname remains a reported claim, not enrollment authorization.
func Hostname() (string, error) { return os.Hostname() }
