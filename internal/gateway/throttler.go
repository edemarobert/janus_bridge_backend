package gateway

import (
	"net/http"
	"sync"
	"time"
)

// AdaptiveThrottler implements adaptive rate limiting to protect legacy backends
type AdaptiveThrottler struct {
	mu                  sync.RWMutex
	requestsPerSecond   int
	currentRPS          int
	lastAdjustmentTime  time.Time
	legacyLatency       time.Duration
	backendHealthy      bool
	maxRequestsInFlight int
	currentInFlight     int
}

// NewAdaptiveThrottler creates a new throttler
func NewAdaptiveThrottler(initialRPS, maxInFlight int) *AdaptiveThrottler {
	return &AdaptiveThrottler{
		requestsPerSecond:   initialRPS,
		currentRPS:          initialRPS,
		maxRequestsInFlight: maxInFlight,
		currentInFlight:     0,
		lastAdjustmentTime:  time.Now(),
		backendHealthy:      true,
	}
}

// Allow checks if a request should be allowed (returns HTTP status code)
func (at *AdaptiveThrottler) Allow() int {
	at.mu.Lock()
	defer at.mu.Unlock()

	if at.currentInFlight >= at.maxRequestsInFlight {
		return http.StatusServiceUnavailable // 503
	}

	at.currentInFlight++
	return http.StatusOK // 200 (allowed)
}

// Release decrements the in-flight request count
func (at *AdaptiveThrottler) Release() {
	at.mu.Lock()
	defer at.mu.Unlock()

	if at.currentInFlight > 0 {
		at.currentInFlight--
	}
}

// RecordLatency records the latency of a legacy backend response
// and adjusts throttling parameters accordingly
func (at *AdaptiveThrottler) RecordLatency(latency time.Duration) {
	at.mu.Lock()
	defer at.mu.Unlock()

	at.legacyLatency = latency

	// If latency is too high (5+ seconds), reduce RPS
	if latency > 5*time.Second {
		at.currentRPS = (at.currentRPS * 90) / 100 // Reduce by 10%
		if at.currentRPS < 1 {
			at.currentRPS = 1
		}
		at.backendHealthy = false
	} else if at.backendHealthy && latency < 1*time.Second {
		// If backend is healthy and latency is low, gradually increase RPS
		if time.Since(at.lastAdjustmentTime) > 30*time.Second {
			at.currentRPS = (at.currentRPS * 110) / 100 // Increase by 10%
			at.lastAdjustmentTime = time.Now()
		}
	}

	// If latency is acceptable, mark backend as healthy
	if latency < 3*time.Second {
		at.backendHealthy = true
	}
}

// GetCurrentRPS returns the current requests per second limit
func (at *AdaptiveThrottler) GetCurrentRPS() int {
	at.mu.RLock()
	defer at.mu.RUnlock()
	return at.currentRPS
}

// GetInFlightCount returns the current number of in-flight requests
func (at *AdaptiveThrottler) GetInFlightCount() int {
	at.mu.RLock()
	defer at.mu.RUnlock()
	return at.currentInFlight
}

// IsBackendHealthy returns whether the backend is considered healthy
func (at *AdaptiveThrottler) IsBackendHealthy() bool {
	at.mu.RLock()
	defer at.mu.RUnlock()
	return at.backendHealthy
}
