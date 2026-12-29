package ratelimit

import (
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	Window          = 15 * time.Minute
	cleanupInterval = time.Minute
)

type bucket struct {
	count   int
	resetAt time.Time
}

type Limiter struct {
	mu        sync.Mutex
	buckets   map[string]bucket
	now       func() time.Time
	nextSweep time.Time
}

func New() *Limiter {
	return NewWithClock(time.Now)
}

func NewWithClock(now func() time.Time) *Limiter {
	return &Limiter{buckets: make(map[string]bucket), now: now}
}

// Allow applies a fixed window scoped to RemoteAddr, bucketName, and optional identity.
// Forwarded headers are intentionally not considered. Identity is normalized for email keys.
func (l *Limiter) Allow(remoteAddr, bucketName, identity string, limit int) bool {
	if limit < 1 {
		return false
	}

	key := bucketName + "\x00" + clientIP(remoteAddr)
	if identity != "" {
		key += "\x00" + strings.ToLower(strings.TrimSpace(identity))
	}
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.nextSweep.IsZero() || !now.Before(l.nextSweep) {
		for existingKey, existingBucket := range l.buckets {
			if !now.Before(existingBucket.resetAt) {
				delete(l.buckets, existingKey)
			}
		}
		l.nextSweep = now.Add(cleanupInterval)
	}

	current, exists := l.buckets[key]
	if !exists || !now.Before(current.resetAt) {
		l.buckets[key] = bucket{count: 1, resetAt: now.Add(Window)}
		return true
	}
	if current.count >= limit {
		return false
	}
	current.count++
	l.buckets[key] = current
	return true
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		remoteAddr = host
	}
	remoteAddr = strings.TrimPrefix(strings.TrimSuffix(remoteAddr, "]"), "[")
	if address, err := netip.ParseAddr(remoteAddr); err == nil {
		return address.Unmap().String()
	}
	return strings.ToLower(remoteAddr)
}
