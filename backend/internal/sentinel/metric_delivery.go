package sentinel

import (
	"context"
	"time"
)

const metricDeliveryPace = time.Second / 16
const metricDeliveryIdleWait = 250 * time.Millisecond
const metricHistoricalBurst = 8

type metricRetryLane struct {
	delay time.Duration
	next  time.Time
}

// Both lanes share one spool and one transport. The boundary classifies local
// admission before/after startup, not the freshness of a source's clock.
type metricDelivery struct {
	queue              *Outbox
	send               func(context.Context, *PendingSample) (SampleReceipt, error)
	boundary           uint64
	historicalAttempts int
	lanes              [2]metricRetryLane
	next               time.Time
	now                func() time.Time
}

func newMetricDelivery(q *Outbox, send func(context.Context, *PendingSample) (SampleReceipt, error)) (*metricDelivery, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.check(); err != nil {
		return nil, err
	}
	return &metricDelivery{queue: q, send: send, boundary: q.state.NextSequence,
		lanes: [2]metricRetryLane{{delay: time.Second}, {delay: time.Second}}, now: time.Now}, nil
}

// attempt reports local integrity/acknowledgment errors to the daemon. An
// unconfirmed transport result retains the head and backs off only its lane.
func (d *metricDelivery) attempt(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, nil
	}
	now := d.now()
	if now.Before(d.next) {
		return false, nil
	}
	order := [2]int{0, 1}
	if d.historicalAttempts >= metricHistoricalBurst {
		order = [2]int{1, 0}
	}
	for _, lane := range order {
		if now.Before(d.lanes[lane].next) {
			continue
		}
		pending, err := d.queue.nextMetricPending(d.boundary, lane == 1)
		if err != nil {
			return false, err
		}
		if pending == nil {
			continue
		}
		if lane == 0 {
			d.historicalAttempts = min(metricHistoricalBurst, d.historicalAttempts+1)
		} else {
			d.historicalAttempts = 0
		}
		receipt, err := d.send(ctx, pending)
		finished := d.now()
		// Pace from completion: a slow request never accumulates burst credit.
		d.next = finished.Add(metricDeliveryPace)
		if err != nil {
			wait := min(time.Minute, d.lanes[lane].delay+initialJitter(d.lanes[lane].delay))
			d.lanes[lane].next = finished.Add(wait)
			d.lanes[lane].delay = min(time.Minute, d.lanes[lane].delay*2)
			return true, nil
		}
		if err = d.queue.Acknowledge(pending, receipt); err != nil {
			return true, err
		}
		d.lanes[lane] = metricRetryLane{delay: time.Second}
		return true, nil
	}
	return false, nil
}
