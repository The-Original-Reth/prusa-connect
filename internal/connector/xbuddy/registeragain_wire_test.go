package xbuddy_test

import (
	"net/http"
	"testing"

	"github.com/prusa3d/prusa-connect/internal/connector/xbuddy"
)

// TestAKnownFingerprintCollectsNoToken is the reported attack on the two
// requests a printer makes. The caller knows a fingerprint and holds no
// credential, which is what a person who may only read devices has.
func TestAKnownFingerprintCollectsNoToken(t *testing.T) {
	t.Parallel()

	printers := newWire(t, xbuddy.ModeToken, testLimit)

	_, held := printers.register(t, "FP-VICTIM")
	printers.approve(t, held)

	if polled, token := printers.poll(t, held); polled != http.StatusOK || token == "" {
		t.Fatalf("the printer's poll answered %d with token %q", polled, token)
	}

	status, asked := printers.register(t, "FP-VICTIM")
	if status != http.StatusOK || asked == held {
		t.Fatalf("the caller was answered %d with code %q, and the printer's own code is %q", status, asked, held)
	}

	if polled, token := printers.poll(t, asked); polled != http.StatusAccepted || token != "" {
		t.Errorf("the caller's poll answered %d with token %q, want 202 and no token", polled, token)
	}

	if polled, token := printers.poll(t, held); polled != http.StatusOK || token == "" {
		t.Errorf("the printer's own code now polls %d with token %q", polled, token)
	}
}
