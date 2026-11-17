package platform

import (
	"context"
	"testing"

	"noc.local/platform/internal/recovery"
)

func TestPhysicalReconciliationRequiresCompleteAuthorityBeforeConnection(t *testing.T) {
	result, err := ReconcilePhysicalRecovery(context.Background(), "invalid connection", recovery.PhysicalQuarantineInputs{}, recovery.PhysicalFiles{}, recovery.PhysicalFiles{}, "Disposable denial fixture")
	if err == nil || result.Completed || result.ReleaseSupported || !result.FreshReviewRequired || len(result.Quarantine) != 0 || len(result.Workspaces) != 0 {
		t.Fatal("untrusted recovery reported committed phases", result, err)
	}
}
