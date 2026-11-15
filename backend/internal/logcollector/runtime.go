package logcollector

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	CaptureCertificates []string            `json:"-"`
	Format              string              `json:"format"`
	SourceID            string              `json:"source_id"`
	Directory           string              `json:"directory"`
	MaxBytes            int64               `json:"max_bytes"`
	MaxEvents           int                 `json:"max_events"`
	ReserveBytes        uint64              `json:"reserve_bytes"`
	PollMilliseconds    int                 `json:"poll_milliseconds"`
	Destination         Destination         `json:"destination"`
	Files               []FileInput         `json:"files"`
	Journals            []JournalInput      `json:"journals"`
	Sentinel            *SentinelProvenance `json:"-"`
}
type Status struct {
	At                      string                      `json:"at"`
	Buffer                  Stats                       `json:"buffer"`
	CapturedThisProcess     uint64                      `json:"captured_this_process"`
	AcknowledgedThisProcess uint64                      `json:"acknowledged_this_process"`
	InputErrors             map[string]string           `json:"input_errors"`
	InputObservations       map[string]InputObservation `json:"input_observations"`
	DeliveryState           string                      `json:"delivery_state"`
	SourceRetentionRisk     string                      `json:"source_retention_risk"`
}

func LoadConfig(path string) (Config, error) {
	raw, err := ReadFile(path, 64<<10, false)
	var cfg Config
	if err != nil || StrictJSON(raw, &cfg) != nil {
		return cfg, errors.New("collector_configuration_unavailable_or_invalid")
	}
	if cfg.Format != "noc/linux-log-collector/v1" || len(cfg.Files)+len(cfg.Journals) < 1 || len(cfg.Files)+len(cfg.Journals) > 32 || cfg.PollMilliseconds < 100 || cfg.PollMilliseconds > 60000 {
		return cfg, errors.New("collector_configuration_limits_invalid")
	}
	ids := map[string]bool{}
	for _, input := range cfg.Files {
		if ids[input.ID] {
			return cfg, errors.New("collector_input_id_duplicate")
		}
		ids[input.ID] = true
	}
	for _, input := range cfg.Journals {
		if ids[input.ID] {
			return cfg, errors.New("collector_input_id_duplicate")
		}
		ids[input.ID] = true
	}
	return cfg, nil
}
func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
func jitter(base time.Duration) time.Duration {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return base
	}
	return base/2 + time.Duration(binary.BigEndian.Uint64(raw[:])%uint64(max(time.Nanosecond, base/2)))
}

// Run keeps input capture independent of network retries. No unacknowledged
// outbox item is evicted and no source checkpoint advances when admission fails.
func Run(ctx context.Context, cfg Config, report func(Status)) error {
	sender, err := NewSender(cfg.Destination, cfg.SourceID)
	if err != nil {
		return err
	}
	defer sender.client.CloseIdleConnections()
	return RunWithDelivery(ctx, cfg, sender.Deliver, report)
}

// RunWithDelivery reuses capture/checkpoints/outbox with an authenticated
// transport supplied by the owning runtime. Delivery must acknowledge only
// confirmed durable item receipts; this function grants no network authority.
func RunWithDelivery(ctx context.Context, cfg Config, deliver func(context.Context, *Store) (int, error), report func(Status)) (resultErr error) {
	if deliver == nil || cfg.PollMilliseconds < 100 || cfg.PollMilliseconds > 60000 || len(cfg.Files)+len(cfg.Journals) < 1 || len(cfg.Files)+len(cfg.Journals) > 32 {
		return errors.New("collector_configuration_limits_invalid")
	}
	prepared, err := Prepare(cfg)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, prepared.Close()) }()
	return prepared.Run(ctx, deliver, report)
}
func (p *Prepared) Run(ctx context.Context, deliver func(context.Context, *Store) (int, error), report func(Status)) error {
	if deliver == nil {
		return errors.New("collector_delivery_required")
	}
	cfg, store, files, journals := p.cfg, p.store, p.files, p.journals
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
	var workers sync.WaitGroup
	var mu sync.Mutex
	inputErrors := map[string]string{}
	inputObservations := map[string]InputObservation{}
	for _, input := range cfg.Files {
		inputObservations[input.ID] = InputObservation{State: "pending"}
	}
	for _, input := range cfg.Journals {
		inputObservations[input.ID] = InputObservation{State: "pending"}
	}
	delivery := "unknown"
	var captured, acknowledged atomic.Uint64
	capture := func(id string, poll func() (int, error)) {
		defer workers.Done()
		for {
			count, err := poll()
			captured.Add(uint64(count))
			mu.Lock()
			inputObservations[id] = CompletedInputPoll(time.Now(), err)
			if err != nil {
				inputErrors[id] = err.Error()
			} else {
				delete(inputErrors, id)
			}
			mu.Unlock()
			if errors.Is(err, ErrIntegrity) {
				stopWith(err)
				return
			}
			if !wait(ctx, time.Duration(cfg.PollMilliseconds)*time.Millisecond) {
				return
			}
		}
	}
	for _, reader := range files {
		workers.Add(1)
		go capture(reader.Input.ID, func() (int, error) { return reader.Poll(ctx, time.Now(), 64) })
	}
	for _, reader := range journals {
		workers.Add(1)
		go capture(reader.Input.ID, func() (int, error) { return reader.Poll(ctx, 64) })
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		backoff := time.Second
		for {
			count, err := deliver(ctx, store)
			acknowledged.Add(uint64(count))
			mu.Lock()
			if err != nil || count == 0 && store.Stats().QueuedEvents > 0 {
				delivery = "unconfirmed"
			} else if count > 0 {
				delivery = "receipt_confirmed"
			} else {
				delivery = "idle"
			}
			mu.Unlock()
			if errors.Is(err, ErrIntegrity) {
				stopWith(err)
				return
			}
			if err != nil || count == 0 && store.Stats().QueuedEvents > 0 {
				if !wait(ctx, jitter(backoff)) {
					return
				}
				backoff = min(60*time.Second, backoff*2)
			} else {
				backoff = time.Second
				if count == 0 && !wait(ctx, 200*time.Millisecond) {
					return
				}
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()
	publishStatus := func() {
		mu.Lock()
		errorsCopy := map[string]string{}
		observationsCopy := map[string]InputObservation{}
		for id, err := range inputErrors {
			errorsCopy[id] = err
		}
		for id, observation := range inputObservations {
			observationsCopy[id] = observation.Clone()
		}
		state := delivery
		mu.Unlock()
		if report != nil {
			report(Status{At: time.Now().UTC().Format(time.RFC3339Nano), Buffer: store.Stats(), CapturedThisProcess: captured.Load(), AcknowledgedThisProcess: acknowledged.Load(), InputErrors: errorsCopy, InputObservations: observationsCopy, DeliveryState: state, SourceRetentionRisk: "source rotation or journal vacuum can exceed local buffering; no end-to-end loss guarantee"})
		}
	}
	publishStatus()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			workers.Wait()
			publishStatus()
			select {
			case err := <-fatal:
				return err
			default:
			}
			return nil
		case <-ticker.C:
			publishStatus()
		}
	}
}

type Prepared struct {
	cfg      Config
	store    *Store
	files    []*FileReader
	journals []*JournalReader
}

func Prepare(cfg Config) (*Prepared, error) {
	if cfg.PollMilliseconds < 100 || cfg.PollMilliseconds > 60000 || len(cfg.Files)+len(cfg.Journals) < 1 || len(cfg.Files)+len(cfg.Journals) > 32 {
		return nil, errors.New("collector_configuration_limits_invalid")
	}
	ids := map[string]bool{}
	for _, f := range cfg.Files {
		if ids[f.ID] {
			return nil, errors.New("collector_input_id_duplicate")
		}
		ids[f.ID] = true
	}
	for _, j := range cfg.Journals {
		if ids[j.ID] {
			return nil, errors.New("collector_input_id_duplicate")
		}
		ids[j.ID] = true
	}
	store, err := Open(Options{Directory: cfg.Directory, SourceID: cfg.SourceID, MaxBytes: cfg.MaxBytes, MaxEvents: cfg.MaxEvents, ReserveBytes: cfg.ReserveBytes, Sentinel: cfg.Sentinel, CaptureCertificates: cfg.CaptureCertificates})
	if err != nil {
		return nil, err
	}
	files := []*FileReader{}
	success := false
	defer func() {
		if !success {
			store.Close()
			for _, reader := range files {
				reader.Close()
			}
		}
	}()
	for _, input := range cfg.Files {
		reader, err := NewFileReader(store, input)
		if err != nil {
			return nil, err
		}
		files = append(files, reader)
	}
	journals := []*JournalReader{}
	for _, input := range cfg.Journals {
		reader, err := NewJournalReader(store, input)
		if err != nil {
			return nil, err
		}
		journals = append(journals, reader)
	}
	success = true
	return &Prepared{cfg, store, files, journals}, nil
}
func (p *Prepared) Close() error {
	for _, r := range p.files {
		r.Close()
	}
	return p.store.Close()
}
