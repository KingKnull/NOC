//go:build !linux

package neighborcapture

import (
	"context"
	"errors"
	"testing"
)

func TestUnsupportedNativeCaptureFailsExplicitly(t *testing.T) {
	if _, e := Capture(context.Background(), testOptions()); !errors.Is(e, ErrUnsupported) {
		t.Fatal("unsupported capture did not fail explicitly", e)
	}
	o := testOptions()
	o.MaxFrames = 0
	if _, e := Capture(context.Background(), o); !errors.Is(e, ErrOptions) {
		t.Fatal("unsupported platform lost configuration validation", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Capture(ctx, testOptions()); !errors.Is(e, context.Canceled) {
		t.Fatal("unsupported platform lost cancellation", e)
	}
}
