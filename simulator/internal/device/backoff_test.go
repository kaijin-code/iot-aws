package device

import (
	"testing"
	"time"
)

func TestBackoffGrowthCapAndReset(t *testing.T) {
	b := newBackoff()
	for i := 0; i < 10; i++ {
		if d := b.Next(); d < 100*time.Millisecond {
			t.Errorf("delay too small: %v", d)
		}
	}
	if b.current != b.max {
		t.Fatalf("expected current capped at %v, got %v", b.max, b.current)
	}
	if d := b.Next(); d < 15*time.Second || d > 45*time.Second {
		t.Errorf("capped delay out of range: %v", d)
	}

	b.Reset()
	if b.current != 0 {
		t.Fatalf("current should reset to 0, got %v", b.current)
	}
	if d := b.Next(); d < 500*time.Millisecond || d > 1500*time.Millisecond {
		t.Errorf("first delay after reset out of range: %v", d)
	}
}

func TestServerName(t *testing.T) {
	if got := serverName("abc-ats.iot.ap-northeast-1.amazonaws.com:8883"); got != "abc-ats.iot.ap-northeast-1.amazonaws.com" {
		t.Errorf("serverName with port = %q", got)
	}
	if got := serverName("abc-ats.iot.ap-northeast-1.amazonaws.com"); got != "abc-ats.iot.ap-northeast-1.amazonaws.com" {
		t.Errorf("serverName without port = %q", got)
	}
}
