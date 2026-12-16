package main

import (
	"strings"
	"testing"
)

func TestWindowResults(t *testing.T) {
	for _, tc := range []struct{ out, state string }{
		{"version=26.1212.4238.0", "no-window"},
		{"version=26.1212.4238.0\r\nregistered\r\nstopped\r\nevent=1000", "stopped"},
		{"open=unknown", "no-window"},
		{"missing", "missing"},
		{"version=26.1212.4238.0\r\nopen=existing", "open"},
		{"open=start", "open"},
		{"register=0x80073CF9\nopen=direct", "open"},
		{"registered\nopen=register", "open"},
		{"background\nerror=0x80071234", "background"},
	} {
		state, _ := parseLaunch(tc.out, 19045)
		if state != tc.state {
			t.Error(tc.out, state, tc.state)
		}
	}
	_, report := parseLaunch("version=26.1212.4238.0\nerror=0xc0000005\nevent=1000\nsensitive-data\nfile=user\ntitle=secret\nstart=secret", 26100)
	if strings.Contains(report, "secret") || strings.Contains(report, "sensitive-data") || strings.Contains(report, "user") || !strings.Contains(report, "0xc0000005") || !strings.Contains(report, "26.1212.4238.0") {
		t.Fatal("diagnostics filter")
	}
}
