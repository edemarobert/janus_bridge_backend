package circuitbreaker

import (
	"fmt"
	"sync"
	"time"
)

// State represents the state of the circuit breaker
type State string

const (
	StateClosed   State = "closed"
	StateOpen     State = "open"
	StateHalfOpen State = "half_open"
)

// CircuitBreaker implements the circuit breaker pattern for legacy system protection
type CircuitBreaker struct {
	mu                  sync.RWMutex
	state               State
	failureCount        int
	successCount        int
	lastFailureTime     time.Time
	lastStateChangeTime time.Time

	maxFailures      int
	maxSuccesses     int
	timeout          time.Duration
	latencyThreshold time.Duration
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(maxFailures int, timeout time.Duration, latencyThreshold time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		state:               StateClosed,
		maxFailures:         maxFailures,
		maxSuccesses:        3,
		timeout:             timeout,
		latencyThreshold:    latencyThreshold,
		lastStateChangeTime: time.Now(),
	}
}

// RecordSuccess records a successful execution
func (cb *CircuitBreaker) RecordSuccess(latency time.Duration) error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	// If latency exceeds threshold, treat as failure
	if latency > cb.latencyThreshold {
		cb.recordFailureLocked()
		return fmt.Errorf("latency threshold exceeded: %v > %v", latency, cb.latencyThreshold)
	}

	switch cb.state {
	case StateClosed:
		cb.failureCount = 0
		return nil

	case StateHalfOpen:
		cb.successCount++
		if cb.successCount >= cb.maxSuccesses {
			cb.state = StateClosed
			cb.failureCount = 0
			cb.successCount = 0
			cb.lastStateChangeTime = time.Now()
		}
		return nil

	case StateOpen:
		return ErrCircuitOpen
	}

	return nil
}

// RecordFailure records a failed execution
func (cb *CircuitBreaker) RecordFailure() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	return cb.recordFailureLocked()
}

// recordFailureLocked records failure without acquiring lock (must be called with lock held)
func (cb *CircuitBreaker) recordFailureLocked() error {
	cb.failureCount++
	cb.lastFailureTime = time.Now()

	switch cb.state {
	case StateClosed:
		if cb.failureCount >= cb.maxFailures {
			cb.state = StateOpen
			cb.lastStateChangeTime = time.Now()
		}
		return nil

	case StateHalfOpen:
		cb.state = StateOpen
		cb.lastStateChangeTime = time.Now()
		return ErrCircuitOpen

	case StateOpen:
		return ErrCircuitOpen
	}

	return nil
}

// Call executes a function if the circuit breaker allows it
func (cb *CircuitBreaker) Call(fn func() (time.Duration, error)) (time.Duration, error) {
	cb.mu.Lock()

	if cb.state == StateOpen {
		if time.Since(cb.lastStateChangeTime) > cb.timeout {
			cb.state = StateHalfOpen
			cb.successCount = 0
			cb.failureCount = 0
			cb.mu.Unlock()
		} else {
			cb.mu.Unlock()
			return 0, ErrCircuitOpen
		}
	} else {
		cb.mu.Unlock()
	}

	latency, err := fn()

	if err != nil {
		cb.RecordFailure()
		return latency, err
	}

	cb.RecordSuccess(latency)
	return latency, nil
}

// GetState returns the current state
func (cb *CircuitBreaker) GetState() State {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// Reset resets the circuit breaker to closed state
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.state = StateClosed
	cb.failureCount = 0
	cb.successCount = 0
	cb.lastStateChangeTime = time.Now()
}
