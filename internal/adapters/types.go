package adapters

import (
	"context"
	"time"
)

// ExecutionRequest represents a request to a legacy system
type ExecutionRequest struct {
	SystemType string                 `json:"system_type"`
	Operation  string                 `json:"operation"`
	Payload    map[string]interface{} `json:"payload"`
	Metadata   map[string]string      `json:"metadata"`
	Timeout    time.Duration          `json:"timeout"`
}

// ExecutionResponse represents a response from a legacy system
type ExecutionResponse struct {
	Success    bool                   `json:"success"`
	Data       map[string]interface{} `json:"data"`
	Error      string                 `json:"error,omitempty"`
	ExecutedAt time.Time              `json:"executed_at"`
	Latency    time.Duration          `json:"latency"`
}

// LegacyExecutor defines the interface for executing operations on legacy systems
type LegacyExecutor interface {
	Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResponse, error)
	HealthCheck(ctx context.Context) error
	Supports(systemType string) bool
}

// AdapterRegistry manages a collection of adapters
type AdapterRegistry struct {
	adapters map[string]LegacyExecutor
}

// NewAdapterRegistry creates a new registry
func NewAdapterRegistry() *AdapterRegistry {
	return &AdapterRegistry{
		adapters: make(map[string]LegacyExecutor),
	}
}

// Register registers an adapter for a system type
func (ar *AdapterRegistry) Register(systemType string, adapter LegacyExecutor) {
	ar.adapters[systemType] = adapter
}

// GetAdapter retrieves an adapter for a system type
func (ar *AdapterRegistry) GetAdapter(systemType string) LegacyExecutor {
	return ar.adapters[systemType]
}

// GetAll returns all registered adapters
func (ar *AdapterRegistry) GetAll() map[string]LegacyExecutor {
	return ar.adapters
}
