package auth

import (
	"sync"
	"time"
)

const (
	MaxLoginFailures = 5
	LockoutDuration  = 15 * time.Minute
)

// loginLimiter counts consecutive failed logins per (client IP, username) and
// locks that pair for LockoutDuration after MaxLoginFailures. State lives in
// process memory by design (single instance); a restart clears it.
type loginLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]*limitEntry
}

type limitEntry struct {
	failures    int
	lockedUntil time.Time
}

func newLoginLimiter(now func() time.Time) *loginLimiter {
	return &loginLimiter{now: now, entries: make(map[string]*limitEntry)}
}

func limitKey(ip, usernameKey string) string { return ip + "\x00" + usernameKey }

// locked reports whether the pair is locked and, if so, for how much longer.
func (l *loginLimiter) locked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if e == nil || e.lockedUntil.IsZero() {
		return false, 0
	}
	if remaining := e.lockedUntil.Sub(l.now()); remaining > 0 {
		return true, remaining
	}
	delete(l.entries, key) // lock expired: start over
	return false, 0
}

func (l *loginLimiter) recordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweepLocked()
	e := l.entries[key]
	if e == nil {
		e = &limitEntry{}
		l.entries[key] = e
	}
	e.failures++
	if e.failures >= MaxLoginFailures {
		e.lockedUntil = l.now().Add(LockoutDuration)
	}
}

func (l *loginLimiter) recordSuccess(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// sweepLocked drops expired locks so the map cannot grow without bound.
func (l *loginLimiter) sweepLocked() {
	if len(l.entries) < 1024 {
		return
	}
	now := l.now()
	for k, e := range l.entries {
		if !e.lockedUntil.IsZero() && !e.lockedUntil.After(now) {
			delete(l.entries, k)
		}
	}
}
