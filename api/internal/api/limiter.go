package api

import (
	"sync"
	"time"
)

// Limiter is a sliding-window counter per key: perMin in the last minute, perDay in the last 24 h.
type Limiter struct {
	perMin, perDay int
	mu             sync.Mutex
	hits           map[string][]time.Time
	now            func() time.Time
	calls          int
}

func NewLimiter(perMin, perDay int) *Limiter {
	return &Limiter{perMin: perMin, perDay: perDay, hits: map[string][]time.Time{}, now: time.Now}
}

// Allow records a hit and reports whether it is within limits.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.calls++
	if l.calls%500 == 0 {
		for k, v := range l.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > 24*time.Hour {
				delete(l.hits, k)
			}
		}
	}
	day := now.Add(-24 * time.Hour)
	var keep []time.Time
	for _, t := range l.hits[key] {
		if t.After(day) {
			keep = append(keep, t)
		}
	}
	minute := now.Add(-time.Minute)
	inMin := 0
	for _, t := range keep {
		if t.After(minute) {
			inMin++
		}
	}
	if len(keep) >= l.perDay {
		l.hits[key] = keep
		return false, keep[0].Add(24 * time.Hour).Sub(now)
	}
	if inMin >= l.perMin {
		l.hits[key] = keep
		return false, time.Minute
	}
	l.hits[key] = append(keep, now)
	return true, 0
}
