// Rate limiting for agent authentication: failures are tracked per source
// (remote address), with exponential backoff between attempts and reset on
// success. In-memory only — a restart clears all records (documented v1.x
// scale). The backoff check runs BEFORE the bcrypt comparison: throttled
// attempts fast-fail and never burn a hash comparison, so the limiter also
// cannot be probed by timing.
package server

import (
	"net"
	"sync"
	"time"
)

// MaxAuthFailures is how many consecutive failures from one source trip
// the limiter; further attempts fast-fail until backoff elapses.
const MaxAuthFailures = 5

// baseBackoff doubles per additional failure beyond the first, capped at
// maxBackoff.
const (
	baseBackoff = time.Second
	maxBackoff  = time.Minute
)

// TestSource, when non-empty, overrides the source identity derived from
// the connection's remote address (tests use it to simulate distinct
// sources dialing from loopback).
var TestSource string

// authLimiter tracks consecutive auth failures per source.
type authLimiter struct {
	mu       sync.Mutex
	failures map[string]*failureRecord
}

type failureRecord struct {
	count     int
	lastFail  time.Time
	lastCheck time.Time // last limiter consultation
}

func newAuthLimiter() *authLimiter {
	return &authLimiter{failures: make(map[string]*failureRecord)}
}

// sourceOf derives the rate-limit key for a connection.
func sourceOf(ctrl interface{ RemoteAddr() net.Addr }) string {
	if TestSource != "" {
		return TestSource
	}
	if ctrl == nil {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(ctrl.RemoteAddr().String()); err == nil {
		return host
	}
	return ctrl.RemoteAddr().String()
}

// throttle reports how long the source must wait before another attempt,
// zero when it may proceed immediately.
func (l *authLimiter) throttle(source string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec, ok := l.failures[source]
	if !ok || rec.count < MaxAuthFailures {
		return 0
	}
	backoff := baseBackoff << uint(rec.count-MaxAuthFailures)
	if backoff > maxBackoff {
		backoff = maxBackoff
	}
	wait := rec.lastFail.Add(backoff).Sub(time.Now())
	if wait < 0 {
		wait = 0
	}
	return wait
}

// recordFailure counts a failed attempt for the source.
func (l *authLimiter) recordFailure(source string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec := l.failures[source]
	if rec == nil {
		rec = &failureRecord{}
		l.failures[source] = rec
	}
	rec.count++
	rec.lastFail = time.Now()
}

// recordSuccess clears the source's record.
func (l *authLimiter) recordSuccess(source string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, source)
}

// ResetRateLimit clears all limiter state (tests isolate with it).
func ResetRateLimit() { sharedLimiter = newAuthLimiter() }

// sharedLimiter is the process-wide limiter instance.
var sharedLimiter = newAuthLimiter()
