package sentinel

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestMetricReplayFreshAndHistoricalProgressWithOngoingAdmissions(t *testing.T) {
	cfg := queueTestConfig(t)
	cfg.MaxEvents = 200
	q := openTestOutbox(t, cfg)
	originals := map[string][]byte{}
	admit := func() {
		r, err := q.Enqueue(context.Background(), validLocalSample())
		if err != nil {
			t.Fatal(err)
		}
		originals[r.EventID], err = CanonicalSampleBytes(r)
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 64; i++ {
		admit()
	}
	var sequences []uint64
	d, err := newMetricDelivery(q, func(_ context.Context, p *PendingSample) (SampleReceipt, error) {
		if !bytes.Equal(p.Canonical, originals[p.Request.EventID]) || p.SHA256 != PayloadSHA256(p.Canonical) {
			t.Fatal("delivery changed admitted original")
		}
		sequence, _ := strconv.ParseUint(p.Request.Sample.Sequence, 10, 64)
		sequences = append(sequences, sequence)
		return acceptedReceipt(p), nil // explicit local receipt fixture
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	d.now = func() time.Time { return now }
	for i := 0; i < 72; i++ {
		if i%9 == 0 {
			admit()
		}
		if attempted, err := d.attempt(context.Background()); err != nil || !attempted {
			t.Fatal("eligible lane did not progress", i, err)
		}
		now = now.Add(metricDeliveryPace)
	}
	var historical, current uint64
	for i, sequence := range sequences {
		if (i+1)%9 == 0 {
			current++
			if sequence != 64+current {
				t.Fatal("current-run opportunity missed or FIFO changed", i, sequence)
			}
		} else {
			historical++
			if sequence != historical {
				t.Fatal("historical FIFO changed", i, sequence)
			}
		}
	}
	if historical != 64 || current != 8 || q.Stats().Events != 0 {
		t.Fatal("continuous current-run arrivals starved or retained history failed to drain", historical, current, q.Stats())
	}
}

func TestMetricReplayFailedHistoricalHeadDoesNotDelayCurrentRun(t *testing.T) {
	cfg := queueTestConfig(t)
	q := openTestOutbox(t, cfg)
	old, err := q.Enqueue(context.Background(), validLocalSample())
	if err != nil {
		t.Fatal(err)
	}
	oldPending, err := q.Next()
	if err != nil {
		t.Fatal(err)
	}
	var oldAttempts, newAttempts int
	d, err := newMetricDelivery(q, func(_ context.Context, p *PendingSample) (SampleReceipt, error) {
		if p.Request.EventID == old.EventID {
			oldAttempts++
			return SampleReceipt{}, errors.New("explicit historical rejection fixture")
		}
		newAttempts++
		return acceptedReceipt(p), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	d.now = func() time.Time { return now }
	if _, err = q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	if attempted, err := d.attempt(context.Background()); err != nil || !attempted {
		t.Fatal(err)
	}
	now = now.Add(metricDeliveryPace)
	if attempted, err := d.attempt(context.Background()); err != nil || !attempted || newAttempts != 1 || oldAttempts != 1 {
		t.Fatal("historical retry delayed current-run delivery", err, oldAttempts, newAttempts)
	}
	for i := 0; i < 8; i++ {
		now = now.Add(metricDeliveryPace)
		if attempted, err := d.attempt(context.Background()); err != nil || attempted {
			t.Fatal("empty live lane amplified historical retries", err)
		}
	}
	retained, err := q.Next()
	if err != nil || !bytes.Equal(retained.Canonical, oldPending.Canonical) || retained.SHA256 != oldPending.SHA256 || q.Stats().Events != 1 {
		t.Fatal("rejected original erased or changed", err)
	}
	producer := q.ProducerID()
	if err = q.Close(); err != nil {
		t.Fatal(err)
	}
	q = openTestOutbox(t, cfg)
	retained, err = q.Next()
	if err != nil || q.ProducerID() != producer || !bytes.Equal(retained.Canonical, oldPending.Canonical) {
		t.Fatal("restart changed failed original/producer", err)
	}
}

func TestMetricReplayPacingBackoffAndCancellationKeepOriginal(t *testing.T) {
	q := openTestOutbox(t, queueTestConfig(t))
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	d, err := newMetricDelivery(q, func(_ context.Context, p *PendingSample) (SampleReceipt, error) {
		return SampleReceipt{}, errors.New("explicit lost response fixture")
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	d.now = func() time.Time { return now }
	for i := 0; i < 10; i++ {
		delay := d.lanes[0].delay
		if attempted, err := d.attempt(context.Background()); err != nil || !attempted {
			t.Fatal(err)
		}
		if attempted, err := d.attempt(context.Background()); err != nil || attempted {
			t.Fatal("attempt pacing permits catch-up burst", err)
		}
		wait := d.lanes[0].next.Sub(now)
		if wait < delay || wait > min(time.Minute, delay+delay/10) || d.lanes[0].delay > time.Minute {
			t.Fatal("retry outside bounded jittered backoff", delay, wait)
		}
		now = d.lanes[0].next
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if attempted, err := d.attempt(ctx); err != nil || attempted || q.Stats().Events != 1 {
		t.Fatal("cancellation removed or sent original", err)
	}
}

func TestMetricReplayExactSequenceBoundaryAndInvalidReceipt(t *testing.T) {
	cfg := queueTestConfig(t)
	q := openTestOutbox(t, cfg)
	q.state.NextSequence = 9007199254740993
	if err := q.persistState(true); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	d, err := newMetricDelivery(q, func(_ context.Context, p *PendingSample) (SampleReceipt, error) {
		r := acceptedReceipt(p)
		r.SHA256 = testFingerprint
		return r, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.Enqueue(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	old, err := q.nextMetricPending(d.boundary, false)
	if err != nil || old.Request.Sample.Sequence != "9007199254740993" {
		t.Fatal("historical frontier rounded", err)
	}
	current, err := q.nextMetricPending(d.boundary, true)
	if err != nil || current.Request.Sample.Sequence != "9007199254740994" {
		t.Fatal("current frontier rounded", err)
	}
	if _, err = d.attempt(context.Background()); err == nil || q.Stats().Events != 2 {
		t.Fatal("unconfirmed receipt erased an original", err)
	}
	if err := os.WriteFile(filepath.Join(cfg.Directory, "unknown-staging"), []byte("inspection required"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = q.nextMetricPending(d.boundary, true); !errors.Is(err, ErrQueueIntegrity) {
		t.Fatal("new selector bypassed whole-spool inspection", err)
	}
}
