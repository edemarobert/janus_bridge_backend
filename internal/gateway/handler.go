package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/janus-bridge/janus-gateway/internal/adapters"
	"github.com/janus-bridge/janus-gateway/internal/auth"
	"github.com/janus-bridge/janus-gateway/internal/cache"
	"github.com/janus-bridge/janus-gateway/internal/circuitbreaker"
	"github.com/janus-bridge/janus-gateway/internal/database"
	"github.com/janus-bridge/janus-gateway/internal/sanitizer"
	"github.com/janus-bridge/janus-gateway/internal/translator"
)

// Handler handles incoming requests to the Janus Gateway
type Handler struct {
	tokenValidator *auth.TokenValidator
	throttler      *AdaptiveThrottler
	cache          *cache.CacheManager
	registry       *adapters.AdapterRegistry
	translator     *translator.Translator
	sanitizer      *sanitizer.ResponseSanitizer
	breaker        *circuitbreaker.CircuitBreaker
	db             *database.Database
}

// NewHandler creates a new gateway handler
func NewHandler(
	tokenValidator *auth.TokenValidator,
	throttler *AdaptiveThrottler,
	cache *cache.CacheManager,
	registry *adapters.AdapterRegistry,
	translator *translator.Translator,
	sanitizer *sanitizer.ResponseSanitizer,
	breaker *circuitbreaker.CircuitBreaker,
	db *database.Database,
) *Handler {
	return &Handler{
		tokenValidator: tokenValidator,
		throttler:      throttler,
		cache:          cache,
		registry:       registry,
		translator:     translator,
		sanitizer:      sanitizer,
		breaker:        breaker,
		db:             db,
	}
}

// Request represents an incoming request to the gateway
type Request struct {
	SystemType string                 `json:"system_type"`
	Operation  string                 `json:"operation"`
	Payload    map[string]interface{} `json:"payload"`
}

// ExecuteRequest is the main handler for legacy system requests
func (h *Handler) ExecuteRequest(w http.ResponseWriter, r *http.Request) {
	// 1. Throttling check
	if status := h.throttler.Allow(); status != http.StatusOK {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": "too many requests"})
		return
	}
	defer h.throttler.Release()

	// 2. JWT validation and claims mapping
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "missing authorization header"})
		return
	}

	tokenString := strings.TrimPrefix(authHeader, "Bearer ")
	claims, err := h.tokenValidator.ValidateToken(tokenString)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	// 3. Parse request
	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
		return
	}

	// 4. Cache-aside pattern: check cache first
	cacheKey := h.generateCacheKey(req.SystemType, req.Operation, req.Payload)
	var cachedResp adapters.ExecutionResponse
	if err := h.cache.Get(r.Context(), cacheKey, &cachedResp); err == nil {
		w.Header().Set("X-Cache", "HIT")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(cachedResp)
		return
	}

	w.Header().Set("X-Cache", "MISS")

	// 5. Get appropriate adapter
	adapter := h.registry.GetAdapter(req.SystemType)
	if adapter == nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "unsupported system type"})
		return
	}

	// 6. Execute with circuit breaker
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	execReq := &adapters.ExecutionRequest{
		SystemType: req.SystemType,
		Operation:  req.Operation,
		Payload:    req.Payload,
		Metadata: map[string]string{
			"user_id": claims.UserID,
		},
		Timeout: 5 * time.Second,
	}

	var execResp *adapters.ExecutionResponse
	latency, err := h.breaker.Call(func() (time.Duration, error) {
		start := time.Now()
		resp, err := adapter.Execute(ctx, execReq)
		latency := time.Since(start)

		if err != nil {
			return latency, err
		}

		execResp = resp
		h.throttler.RecordLatency(latency)
		return latency, nil
	})

	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": "backend service unavailable", "details": err.Error()})
		return
	}

	// 7. Sanitize response
	execResp.Data = h.sanitizer.SanitizeResponse(execResp.Data)

	// 8. Cache response
	h.cache.Set(r.Context(), cacheKey, execResp, 5*time.Minute)

	// 9. Log to database
	go func() {
		auditLog := &database.AuditLog{
			UserID:     claims.UserID,
			SystemType: req.SystemType,
			Operation:  req.Operation,
			StatusCode: 200,
			Latency:    latency.Milliseconds(),
		}
		h.db.LogAudit(context.Background(), auditLog)
	}()

	// 10. Return response
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Latency", latency.String())
	json.NewEncoder(w).Encode(execResp)
}

// HealthCheck handles health check requests
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	health := map[string]interface{}{
		"status":     "ok",
		"throttler":  h.throttler.GetCurrentRPS(),
		"in_flight":  h.throttler.GetInFlightCount(),
		"circuit":    h.breaker.GetState(),
		"backend_ok": h.throttler.IsBackendHealthy(),
		"timestamp":  time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

// generateCacheKey creates a cache key from request parameters
func (h *Handler) generateCacheKey(systemType, operation string, _ map[string]interface{}) string {
	// Simple key generation - could be improved with hash
	return "janus:" + systemType + ":" + operation
}
