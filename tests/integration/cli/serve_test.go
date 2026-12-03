package cli_test

import (
	"strings"
	"testing"
)

func TestServe_RejectsBadAddresses(t *testing.T) {
	for name, addr := range map[string]string{
		"no port":         "127.0.0.1",
		"non-numeric":     "127.0.0.1:http",
		"port too large":  "127.0.0.1:70000",
		"negative port":   "127.0.0.1:-1",
		"empty":           "",
		"garbage":         "not an address",
		"too many colons": "1:2:3:4",
	} {
		_, err := run(t, "serve", "--address", addr)
		if err == nil || !strings.Contains(err.Error(), "--address") {
			t.Errorf("%s (%q): got %v, want an --address error", name, addr, err)
		}
	}
}

func TestServe_AcceptsNoBrowserFlag(t *testing.T) {
	// An invalid address fails validation before anything starts, so this never serves or opens a
	// browser, but it proves the flag exists and parses.
	_, err := run(t, "serve", "--no-browser", "--address", "not-an-address")
	if err == nil || !strings.Contains(err.Error(), "--address") {
		t.Errorf("got %v", err)
	}
}
