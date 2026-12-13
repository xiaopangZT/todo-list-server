package testenv

import (
	"sync"
	"time"
)

// Clock is a controllable clock: it starts at the real current time and only
// moves when Advance is called, so time-dependent rules (session expiry,
// login lockout) are tested without real waiting.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func NewClock() *Clock { return &Clock{now: time.Now().UTC()} }

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
