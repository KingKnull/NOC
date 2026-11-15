package sentinel

import (
	"context"
	"testing"
	"time"
)

func TestRequestBudgetExcludesOnlyPacingAndAccumulatesNetworkTime(t *testing.T) {
	ctx, budget := newRequestBudget(context.Background(), 120*time.Millisecond, 1024, 1024, time.Time{})
	defer budget.close()
	time.Sleep(35 * time.Millisecond)
	budget.pause()
	select {
	case <-ctx.Done():
		t.Fatal("local pacing consumed network budget")
	case <-time.After(150 * time.Millisecond):
	}
	budget.resume()
	time.Sleep(35 * time.Millisecond)
	budget.pause()
	time.Sleep(150 * time.Millisecond)
	budget.finishUpload()
	// Once a response begins, a body writer cannot pause its timer again.
	budget.pause()
	select {
	case <-ctx.Done():
	case <-time.After(100 * time.Millisecond):
		t.Fatal("network time was reset or response timer remained paused")
	}
}

func TestRequestBudgetWallDeadlineExpiryAndCallerCancellation(t *testing.T) {
	for _, mode := range []string{"wall", "expiry", "caller"} {
		t.Run(mode, func(t *testing.T) {
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			expires := time.Time{}
			if mode == "expiry" {
				expires = time.Now().Add(60 * time.Millisecond)
			}
			ctx, budget := newRequestBudget(parent, 20*time.Millisecond, 1, 1024, expires)
			defer budget.close()
			budget.pause()
			if mode == "caller" {
				cancel()
			}
			select {
			case <-ctx.Done():
			case <-time.After(650 * time.Millisecond):
				t.Fatal("unbounded paused request")
			}
		})
	}
	if got := requestWallLimit(time.Minute, MaxSampleBytes, 1024); got != time.Minute+8192*time.Second+400*time.Millisecond {
		t.Fatal("maximum valid payload/rate has incorrect finite bound", got)
	}
	if got := requestWallLimit(time.Second, 0, 1024); got != time.Second {
		t.Fatal("empty request gained payload time", got)
	}
}

func TestRequestBudgetStoppedCallbacksCannotCancelResumedBudget(t *testing.T) {
	ctx, budget := newRequestBudget(context.Background(), time.Second, 1024, 1024, time.Time{})
	defer budget.close()
	for range 500 {
		budget.pause()
		budget.resume()
	}
	if ctx.Err() != nil {
		t.Fatal("stopped callback cancelled resumed request")
	}
	budget.mu.Lock()
	remaining := budget.remaining
	budget.mu.Unlock()
	if remaining > time.Second || remaining < 800*time.Millisecond {
		t.Fatal("timer transitions inflated or consumed unexpected network time", remaining)
	}
}
