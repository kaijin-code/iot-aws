package mqtt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrokerURL(t *testing.T) {
	cases := map[string]string{
		"abc-ats.iot.ap-northeast-1.amazonaws.com":      "ssl://abc-ats.iot.ap-northeast-1.amazonaws.com:8883",
		"abc-ats.iot.ap-northeast-1.amazonaws.com:8883": "ssl://abc-ats.iot.ap-northeast-1.amazonaws.com:8883",
	}
	for input, want := range cases {
		if got := brokerURL(input); got != want {
			t.Errorf("brokerURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLoadTLSConfigErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadTLSConfig(filepath.Join(dir, "missing.pem"), "cert", "key", "host"); err == nil {
		t.Error("expected error for missing CA file")
	}

	badCA := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(badCA, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTLSConfig(badCA, "cert", "key", "host"); err == nil || !strings.Contains(err.Error(), "no valid certificate") {
		t.Errorf("expected invalid CA error, got %v", err)
	}
}
