package app

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Per-account sign-in throttling complements the per-IP request limiter.
// Credential stuffing from many addresses against one account is slowed down
// with a growing delay instead of a permanent lock, so an attacker cannot
// lock a real customer out for longer than loginMaximumLockout.
//
// The key is the normalized email address whether or not an account exists,
// so throttling responses never reveal which addresses are registered.
// State is kept in process memory: it resets on restart and is not shared
// between multiple Launch processes.
const (
	loginFreeFailures   = 5
	loginFailureMemory  = 15 * time.Minute
	loginFirstLockout   = 30 * time.Second
	loginMaximumLockout = 15 * time.Minute
	loginThrottleLimit  = 50000
)

type loginAttempts struct {
	failures     int
	lastFailure  time.Time
	blockedUntil time.Time
}

type loginThrottle struct {
	mu      sync.Mutex
	entries map[string]loginAttempts
	clock   func() time.Time
}

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{entries: map[string]loginAttempts{}, clock: time.Now}
}

func loginThrottleKey(address string) string {
	key := strings.ToLower(strings.TrimSpace(address))
	if len(key) > 254 {
		key = key[:254]
	}
	return key
}

func (l *loginThrottle) stale(entry loginAttempts, at time.Time) bool {
	return !at.Before(entry.lastFailure.Add(loginFailureMemory)) && !at.Before(entry.blockedUntil)
}

// retryAfter reports how long the key must wait before another attempt.
func (l *loginThrottle) retryAfter(key string) time.Duration {
	if l == nil || key == "" {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[key]
	if !ok {
		return 0
	}
	at := l.clock()
	if l.stale(entry, at) {
		delete(l.entries, key)
		return 0
	}
	if wait := entry.blockedUntil.Sub(at); wait > 0 {
		return wait
	}
	return 0
}

// fail records one rejected credential check. After loginFreeFailures the
// lockout starts at loginFirstLockout and doubles up to loginMaximumLockout.
func (l *loginThrottle) fail(key string) {
	if l == nil || key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	at := l.clock()
	entry, ok := l.entries[key]
	if ok && l.stale(entry, at) {
		entry, ok = loginAttempts{}, false
	}
	if !ok && len(l.entries) >= loginThrottleLimit {
		l.evict(at)
	}
	entry.failures++
	entry.lastFailure = at
	if entry.failures >= loginFreeFailures {
		lockout := loginMaximumLockout
		if steps := entry.failures - loginFreeFailures; steps < 10 {
			lockout = min(loginFirstLockout<<steps, loginMaximumLockout)
		}
		entry.blockedUntil = at.Add(lockout)
	}
	l.entries[key] = entry
}

func (l *loginThrottle) succeed(key string) {
	if l == nil || key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// evict drops stale entries first, then the oldest unblocked entry (falling back
// to the oldest blocked entry only if every slot is actively locked out).
func (l *loginThrottle) evict(at time.Time) {
	oldestUnblockedKey, oldestBlockedKey := "", ""
	var oldestUnblocked, oldestBlocked time.Time
	for key, entry := range l.entries {
		if l.stale(entry, at) {
			delete(l.entries, key)
			continue
		}
		if entry.blockedUntil.After(at) {
			if oldestBlockedKey == "" || entry.lastFailure.Before(oldestBlocked) {
				oldestBlockedKey, oldestBlocked = key, entry.lastFailure
			}
			continue
		}
		if oldestUnblockedKey == "" || entry.lastFailure.Before(oldestUnblocked) {
			oldestUnblockedKey, oldestUnblocked = key, entry.lastFailure
		}
	}
	if len(l.entries) >= loginThrottleLimit {
		if oldestUnblockedKey != "" {
			delete(l.entries, oldestUnblockedKey)
		} else if oldestBlockedKey != "" {
			delete(l.entries, oldestBlockedKey)
		}
	}
}

func (l *loginThrottle) sweep() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	at := l.clock()
	for key, entry := range l.entries {
		if l.stale(entry, at) {
			delete(l.entries, key)
		}
	}
}

func loginThrottled(wait time.Duration) error {
	seconds := int((wait + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return &Error{Status: 429, Code: "LOGIN_THROTTLED", Message: fmt.Sprintf("登录失败次数过多，请在 %d 秒后重试", seconds), RetryAfter: seconds}
}
