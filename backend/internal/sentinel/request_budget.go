package sentinel

import (
	"context"
	"sync"
	"time"
)

// requestBudget excludes only intentional local pacing waits from the network
// budget. A separate deadline bounds all wall time, even if pacing never ends.
// Timer generations prevent a stopped callback from expiring a resumed budget.
type requestBudget struct {
	mu          sync.Mutex
	remaining   time.Duration
	started     time.Time
	generation  uint64
	paused      bool
	uploadEnded bool
	closed      bool
	timer       *time.Timer
	cancel      context.CancelFunc
	cancelWall  context.CancelFunc
}

func requestWallLimit(network time.Duration, bodyBytes int, rate int64) time.Duration {
	if bodyBytes == 0 {
		return network
	}
	// At most two request bodies compete, each reserving at most one 100ms
	// chunk. Include cancelled reservations and round payload time upward.
	payload := (int64(bodyBytes)*int64(time.Second) + rate - 1) / rate
	return network + 2*time.Duration(payload) + 400*time.Millisecond
}

func newRequestBudget(parent context.Context, network time.Duration, bodyBytes int, rate int64, expires time.Time) (context.Context, *requestBudget) {
	deadline := time.Now().Add(requestWallLimit(network, bodyBytes, rate))
	if !expires.IsZero() && expires.Before(deadline) {
		deadline = expires
	}
	wall, cancelWall := context.WithDeadline(parent, deadline)
	ctx, cancel := context.WithCancel(wall)
	b := &requestBudget{remaining: network, cancel: cancel, cancelWall: cancelWall}
	b.startLocked()
	return ctx, b
}

func (b *requestBudget) startLocked() {
	b.started = time.Now()
	b.generation++
	generation := b.generation
	b.timer = time.AfterFunc(b.remaining, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if !b.closed && !b.paused && b.generation == generation {
			b.cancel()
		}
	})
}

func (b *requestBudget) pause() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.paused || b.uploadEnded {
		return
	}
	b.timer.Stop()
	b.generation++
	b.remaining -= time.Since(b.started)
	if b.remaining <= 0 {
		b.cancel()
		return
	}
	b.paused = true
}

func (b *requestBudget) resume() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed && b.paused {
		b.paused = false
		b.startLocked()
	}
}

// An early response or body Close cannot retain a paused response-read timer.
func (b *requestBudget) finishUpload() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.uploadEnded = true
	if !b.closed && b.paused {
		b.paused = false
		b.startLocked()
	}
}

func (b *requestBudget) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.generation++
	b.timer.Stop()
	b.cancel()
	b.cancelWall()
}
