package ai

import (
	"errors"
	"sync"
	"time"
)

// ErrCircuitOpen is returned while a provider circuit is open.
var ErrCircuitOpen = errors.New("ai: provider circuit is open")

// ErrRetryBudget is returned when the process retry budget is exhausted.
var ErrRetryBudget = errors.New("ai: retry budget exhausted")

// CircuitBreaker is a process-local consecutive-failure breaker.
type CircuitBreaker struct {
	mu           sync.Mutex
	threshold    int
	openDuration time.Duration
	failures     int
	openUntil    time.Time
	now          func() time.Time
}

// NewCircuitBreaker creates a breaker. A threshold <= 0 disables it.
func NewCircuitBreaker(threshold int, openDuration time.Duration) *CircuitBreaker {
	if threshold <= 0 {
		return nil
	}
	if openDuration <= 0 {
		openDuration = 30 * time.Second
	}
	return &CircuitBreaker{
		threshold:    threshold,
		openDuration: openDuration,
		now:          time.Now,
	}
}

// Allow reports whether a request may be attempted.
func (b *CircuitBreaker) Allow() bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.openUntil.IsZero() {
		return true
	}
	if b.now().Before(b.openUntil) {
		return false
	}
	// Cooldown elapsed: allow a half-open probe.
	b.openUntil = time.Time{}
	b.failures = 0
	return true
}

// Record updates the breaker after one provider operation.
func (b *CircuitBreaker) Record(success bool) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if success {
		b.failures = 0
		b.openUntil = time.Time{}
		return
	}
	b.failures++
	if b.failures >= b.threshold {
		b.openUntil = b.now().Add(b.openDuration)
	}
}

// RetryBudget is a process-local token bucket for provider retries.
type RetryBudget struct {
	mu           sync.Mutex
	capacity     float64
	tokens       float64
	refillPerSec float64
	lastRefill   time.Time
	now          func() time.Time
}

// NewRetryBudget creates a budget. A rate <= 0 disables it.
func NewRetryBudget(perMinute int) *RetryBudget {
	if perMinute <= 0 {
		return nil
	}
	now := time.Now()
	return &RetryBudget{
		capacity:     float64(perMinute),
		tokens:       float64(perMinute),
		refillPerSec: float64(perMinute) / 60,
		lastRefill:   now,
		now:          time.Now,
	}
}

// Allow consumes one retry token.
func (b *RetryBudget) Allow() bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if elapsed := now.Sub(b.lastRefill).Seconds(); elapsed > 0 {
		b.tokens += elapsed * b.refillPerSec
		if b.tokens > b.capacity {
			b.tokens = b.capacity
		}
		b.lastRefill = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
