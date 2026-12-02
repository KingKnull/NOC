package platform

import (
	"context"
	"testing"
	"time"
)

func TestAssessmentBudgetPreservesShorterCallerDeadline(t *testing.T) {
	ctx, cancel := boundedAssessmentContext(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > assessmentTimeout || time.Until(deadline) < 4*time.Second {
		t.Fatal("assessment has no independent five-second request budget")
	}
	parent, end := context.WithTimeout(context.Background(), time.Second)
	defer end()
	shorter, stop := boundedAssessmentContext(parent)
	defer stop()
	want, _ := parent.Deadline()
	got, _ := shorter.Deadline()
	if !got.Equal(want) {
		t.Fatal("assessment extended a shorter caller deadline")
	}
}
