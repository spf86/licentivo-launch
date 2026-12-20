package app

import (
	"errors"
	"testing"
	"time"
)

func TestLoginThrottleDelaysRepeatedFailuresAndRecovers(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newLoginThrottle()
	l.clock = func() time.Time { return at }
	key := loginThrottleKey("  Buyer@Example.TEST ")
	if key != "buyer@example.test" {
		t.Fatalf("key was not normalized: %q", key)
	}
	for i := 1; i < loginFreeFailures; i++ {
		l.fail(key)
		if wait := l.retryAfter(key); wait != 0 {
			t.Fatalf("failure %d should not be throttled yet, got %s", i, wait)
		}
	}
	l.fail(key)
	if wait := l.retryAfter(key); wait != loginFirstLockout {
		t.Fatalf("first lockout = %s, want %s", wait, loginFirstLockout)
	}
	at = at.Add(loginFirstLockout)
	l.fail(key)
	if wait := l.retryAfter(key); wait != 2*loginFirstLockout {
		t.Fatalf("second lockout = %s, want doubled", wait)
	}
	for range 20 {
		l.fail(key)
	}
	if wait := l.retryAfter(key); wait != loginMaximumLockout {
		t.Fatalf("lockout must be capped at %s, got %s", loginMaximumLockout, wait)
	}
	at = at.Add(loginMaximumLockout)
	if wait := l.retryAfter(key); wait != 0 {
		t.Fatalf("lockout did not expire: %s", wait)
	}
	l.fail(key)
	l.succeed(key)
	if wait := l.retryAfter(key); wait != 0 || len(l.entries) != 0 {
		t.Fatal("successful sign-in did not clear the failure history")
	}
}

func TestLoginThrottleForgetsOldFailuresAndStaysBounded(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newLoginThrottle()
	l.clock = func() time.Time { return at }
	for range loginFreeFailures - 1 {
		l.fail("a@example.test")
	}
	at = at.Add(loginFailureMemory)
	l.fail("a@example.test")
	if wait := l.retryAfter("a@example.test"); wait != 0 {
		t.Fatal("failures older than the memory window were still counted")
	}
	for i := range loginThrottleLimit + 10 {
		l.fail(string(rune('a'+i%26)) + time.Duration(i).String())
	}
	if len(l.entries) > loginThrottleLimit {
		t.Fatalf("throttle grew past its bound: %d", len(l.entries))
	}
	var nilThrottle *loginThrottle
	nilThrottle.fail("x")
	if nilThrottle.retryAfter("x") != 0 {
		t.Fatal("nil throttle must be inert")
	}
}

func TestLoginThrottledErrorCarriesRetryAfter(t *testing.T) {
	var failure *Error
	if !errors.As(loginThrottled(1500*time.Millisecond), &failure) || failure.Status != 429 || failure.Code != "LOGIN_THROTTLED" || failure.RetryAfter != 2 {
		t.Fatalf("unexpected throttle error: %+v", failure)
	}
}
