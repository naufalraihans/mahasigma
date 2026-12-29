package ratelimit

import (
	"testing"
	"time"
)

func TestFixedWindowLimitBoundaryAndExpiry(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.FixedZone("GMT+7", 7*60*60))
	limiter := NewWithClock(func() time.Time { return now })

	for attempt := 1; attempt <= 5; attempt++ {
		if !limiter.Allow("192.0.2.10:1000", "login", " User@Example.COM ", 5) {
			t.Fatalf("attempt %d was rejected before the limit", attempt)
		}
	}
	if limiter.Allow("192.0.2.10:2000", "login", "user@example.com", 5) {
		t.Fatal("sixth attempt was allowed within the fixed window")
	}

	now = now.Add(Window - time.Nanosecond)
	if limiter.Allow("192.0.2.10:3000", "login", "user@example.com", 5) {
		t.Fatal("attempt was allowed before the fixed window expired")
	}

	now = now.Add(time.Nanosecond)
	if !limiter.Allow("192.0.2.10:4000", "login", "user@example.com", 5) {
		t.Fatal("attempt was rejected at the fixed-window boundary")
	}
}

func TestBucketsAreScopedByIPAndNormalizedIdentity(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	limiter := NewWithClock(func() time.Time { return now })
	if !limiter.Allow("192.0.2.10:1000", "login", "person@example.com", 1) {
		t.Fatal("initial attempt was rejected")
	}
	if limiter.Allow("192.0.2.10:2000", "login", " PERSON@example.com ", 1) {
		t.Fatal("case and whitespace created a separate email bucket")
	}
	if !limiter.Allow("192.0.2.11:1000", "login", "person@example.com", 1) {
		t.Fatal("a different IP shared the first IP's bucket")
	}
	if !limiter.Allow("192.0.2.10:3000", "login", "other@example.com", 1) {
		t.Fatal("a different email shared the first email's bucket")
	}
}

func TestExpiredBucketsAreReclaimed(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	limiter := NewWithClock(func() time.Time { return now })
	if !limiter.Allow("192.0.2.10:1000", "email", "", 3) {
		t.Fatal("initial request was rejected")
	}
	if got := len(limiter.buckets); got != 1 {
		t.Fatalf("bucket count = %d, want 1", got)
	}

	now = now.Add(Window + cleanupInterval)
	if !limiter.Allow("192.0.2.11:1000", "email", "", 3) {
		t.Fatal("new request was rejected after the window expired")
	}
	if got := len(limiter.buckets); got != 1 {
		t.Fatalf("expired bucket was not reclaimed; bucket count = %d", got)
	}
}

func TestIPv6TextualFormsShareIPBucket(t *testing.T) {
	limiter := NewWithClock(func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) })
	for attempt := 0; attempt < 2; attempt++ {
		remoteAddr := "[2001:db8::1]:1000"
		if !limiter.Allow(remoteAddr, "email", "", 1) && attempt == 0 {
			t.Fatal("initial request was rejected")
		}
		if attempt == 1 && limiter.Allow("[2001:0db8::1]:2000", "email", "", 1) {
			t.Fatal("IPv6 textual form or forwarded identity bypassed the bucket")
		}
	}
}
