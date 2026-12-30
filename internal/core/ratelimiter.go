package core

import (
	"sync"
	"time"
)

type RateLimiter struct {
	mu      sync.Mutex
	window  time.Duration
	max     int
	storage map[int64][]time.Time
}

func NewRateLimiter(windowSeconds, maxRequests int) *RateLimiter {
	return &RateLimiter{
		window:  time.Duration(windowSeconds) * time.Second,
		max:     maxRequests,
		storage: make(map[int64][]time.Time),
	}
}

func (r *RateLimiter) IsRateLimited(chatID int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	kept := r.storage[chatID][:0]
	for _, t := range r.storage[chatID] {
		if now.Sub(t) < r.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.max {
		r.storage[chatID] = kept
		return true
	}
	r.storage[chatID] = append(kept, now)
	return false
}

type RateLimitStatus struct {
	Available  bool
	Type       string
	ActiveKeys int
}

func (r *RateLimiter) Status() RateLimitStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return RateLimitStatus{Available: true, Type: "in-memory", ActiveKeys: len(r.storage)}
}