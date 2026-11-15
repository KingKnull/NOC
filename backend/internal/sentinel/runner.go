package sentinel

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type Schedule struct {
	Collector Collector
	Interval  time.Duration
	Timeout   time.Duration
}

// Sink must observe cancellation and complete within the collection deadline.
// A successful local sink does not assert central receipt or storage durability.
type Sink interface {
	Publish(context.Context, Sample) error
}

type SinkFunc func(context.Context, Sample) error

func (f SinkFunc) Publish(ctx context.Context, sample Sample) error { return f(ctx, sample) }

type CollectorHealth struct {
	Collector    string    `json:"collector"`
	ObservedAt   time.Time `json:"observed_at"`
	State        string    `json:"state"`
	Code         string    `json:"code,omitempty"`
	Measurements int       `json:"measurements"`
}

type Runner struct {
	Schedules      []Schedule
	Sink           Sink
	ConfigRevision uint64
	ConfigSHA256   string
	MaxConcurrent  int
	Report         func(CollectorHealth)
	sequence       atomic.Uint64
	reportMu       sync.Mutex
	running        atomic.Bool
}

func (r *Runner) validate() error {
	if len(r.Schedules) < 1 || len(r.Schedules) > 10 || r.Sink == nil || r.ConfigRevision == 0 || len(r.ConfigSHA256) != 64 || r.MaxConcurrent < 1 || r.MaxConcurrent > 10 {
		return errors.New("sentinel_runner_configuration_invalid")
	}
	for _, char := range r.ConfigSHA256 {
		if char < '0' || char > '9' {
			if char < 'a' || char > 'f' {
				return errors.New("sentinel_config_hash_invalid")
			}
		}
	}
	names := map[string]bool{}
	for _, schedule := range r.Schedules {
		if schedule.Collector == nil || schedule.Collector.Name() == "" || names[schedule.Collector.Name()] || schedule.Interval < time.Second || schedule.Interval > time.Hour || schedule.Timeout < 100*time.Millisecond || schedule.Timeout > schedule.Interval {
			return errors.New("sentinel_runner_schedule_invalid")
		}
		names[schedule.Collector.Name()] = true
	}
	return nil
}

func (r *Runner) health(h CollectorHealth) {
	if r.Report == nil {
		return
	}
	r.reportMu.Lock()
	defer r.reportMu.Unlock()
	r.Report(h)
}

type collectionBaselineResetter interface{ resetCollectionBaselines() }

func resetCollectorBaselines(c Collector) {
	if resetter, ok := c.(collectionBaselineResetter); ok {
		resetter.resetCollectionBaselines()
	}
}

func (r *Runner) collect(ctx context.Context, schedule Schedule) error {
	ctx, cancel := context.WithTimeout(ctx, schedule.Timeout)
	defer cancel()
	collection, err := schedule.Collector.Collect(ctx)
	health := CollectorHealth{Collector: schedule.Collector.Name(), ObservedAt: time.Now().UTC(), State: "unavailable"}
	if err != nil {
		health.Code = sourceCode(err)
		r.health(health)
		return err
	}
	if err = ctx.Err(); err != nil {
		resetCollectorBaselines(schedule.Collector)
		health.Code = "collection_canceled"
		r.health(health)
		return err
	}
	sequence := r.sequence.Add(1)
	if sequence == 0 {
		return errors.New("sentinel_sequence_exhausted")
	}
	sample := Sample{Format: SampleFormat, Collector: schedule.Collector.Name(), Sequence: strconv.FormatUint(sequence, 10), IdentityState: "unenrolled", ConfigRevision: strconv.FormatUint(r.ConfigRevision, 10), ConfigSHA256: r.ConfigSHA256, Collection: collection}
	if err = r.Sink.Publish(ctx, sample); err != nil {
		resetCollectorBaselines(schedule.Collector)
		health.Code = "publication_unconfirmed"
		r.health(health)
		return err
	}
	health.State = "collected"
	health.Measurements = len(collection.Measurements)
	for _, capability := range collection.Capabilities {
		if capability.State != "available" && capability.State != "disabled" {
			health.State = "partial"
			break
		}
	}
	r.health(health)
	return nil
}

// CollectOnce visits each configured collector once. It reports failures instead
// of fabricating missing observations or suppressing a failed publication.
func (r *Runner) CollectOnce(ctx context.Context) error {
	if err := r.validate(); err != nil {
		return err
	}
	if !r.running.CompareAndSwap(false, true) {
		return errors.New("sentinel_runner_already_running")
	}
	defer r.running.Store(false)
	var result error
	for _, schedule := range r.Schedules {
		if err := ctx.Err(); err != nil {
			return errors.Join(result, err)
		}
		result = errors.Join(result, r.collect(ctx, schedule))
	}
	return result
}

func scheduledWait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func initialJitter(interval time.Duration) time.Duration {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return interval / 10
	}
	return time.Duration(binary.BigEndian.Uint64(raw[:]) % uint64(interval/10+1))
}

// Run does not overlap a collector's observations. Bounded concurrency and
// startup jitter limit local work and synchronized fleet collection pressure.
// Collector and Sink implementations are required to honor context deadlines.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.validate(); err != nil {
		return err
	}
	if !r.running.CompareAndSwap(false, true) {
		return errors.New("sentinel_runner_already_running")
	}
	defer r.running.Store(false)
	sem := make(chan struct{}, r.MaxConcurrent)
	var workers sync.WaitGroup
	for _, schedule := range r.Schedules {
		workers.Add(1)
		go func(schedule Schedule) {
			defer workers.Done()
			if !scheduledWait(ctx, initialJitter(schedule.Interval)) {
				return
			}
			for {
				select {
				case <-ctx.Done():
					return
				case sem <- struct{}{}:
				}
				started := time.Now()
				_ = r.collect(ctx, schedule)
				<-sem
				if !scheduledWait(ctx, max(time.Millisecond, schedule.Interval-time.Since(started))) {
					return
				}
			}
		}(schedule)
	}
	workers.Wait()
	return nil
}
