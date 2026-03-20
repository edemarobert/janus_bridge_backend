package database

import "time"

// UserCredential maps modern user to legacy system credentials
type UserCredential struct {
	ID             int
	UserID         string
	SystemType     string
	LegacyUsername string
	LegacyPassword string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// AuditLog records all legacy system requests and responses
type AuditLog struct {
	ID             int64
	UserID         string
	SystemType     string
	Operation      string
	RequestPayload string
	ResponseData   string
	StatusCode     int
	Latency        int64 // milliseconds
	ErrorMessage   string
	CreatedAt      time.Time
}

// SystemConfig holds configuration for legacy systems
type SystemConfig struct {
	ID             int
	SystemType     string
	Host           string
	Port           int
	ConnectionType string // "ssh", "vpn", "direct"
	MaxRetries     int
	Timeout        int // seconds
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// RequestMetadata tracks request patterns and performance
type RequestMetadata struct {
	ID           int64
	SystemType   string
	Operation    string
	CacheHit     bool
	ResponseTime int64 // milliseconds
	Timestamp    time.Time
}
