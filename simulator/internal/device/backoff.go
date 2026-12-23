package device

import (
	"fmt"
	"math/rand/v2"
	"time"
)

type backoff struct {
	base    time.Duration
	max     time.Duration
	current time.Duration
}

func newBackoff() *backoff {
	return &backoff{base: time.Second, max: 30 * time.Second}
}

func (b *backoff) Next() time.Duration {
	if b.current == 0 {
		b.current = b.base
	} else {
		b.current *= 2
		if b.current > b.max {
			b.current = b.max
		}
	}
	jitter := 0.5 + rand.Float64()
	d := time.Duration(float64(b.current) * jitter)
	if d < 100*time.Millisecond {
		d = 100 * time.Millisecond
	}
	return d
}

func (b *backoff) Reset() {
	b.current = 0
}

func (b *backoff) String() string {
	return fmt.Sprintf("backoff(current=%s,max=%s)", b.current, b.max)
}
