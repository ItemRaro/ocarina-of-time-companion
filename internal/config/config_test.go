package config

import (
	"testing"
	"time"
)

func TestParseEvery(t *testing.T) {
	for in, want := range map[string]time.Duration{"": 0, "5m": 5 * time.Minute, "5": 5 * time.Minute, "30s": 30 * time.Second, "0.5": 30 * time.Second} {
		if got, err := ParseEvery(in); err != nil || got != want {
			t.Errorf("%q = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"100ms", "soon", "-5m"} {
		if _, err := ParseEvery(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if (Config{}).Every() != time.Second {
		t.Error("default is not near real time")
	}
}
