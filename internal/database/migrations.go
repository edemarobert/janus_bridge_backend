package database

import (
	"fmt"
)

// InitSchema creates all required tables if they don't exist
func (d *Database) InitSchema() error {
	schema := `
	-- User credentials mapping
	CREATE TABLE IF NOT EXISTS user_credentials (
		id SERIAL PRIMARY KEY,
		user_id VARCHAR(255) NOT NULL,
		system_type VARCHAR(50) NOT NULL,
		legacy_username VARCHAR(255) NOT NULL,
		legacy_password VARCHAR(255) NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(user_id, system_type)
	);

	-- Audit logs for all requests
	CREATE TABLE IF NOT EXISTS audit_logs (
		id BIGSERIAL PRIMARY KEY,
		user_id VARCHAR(255) NOT NULL,
		system_type VARCHAR(50) NOT NULL,
		operation VARCHAR(255) NOT NULL,
		request_payload TEXT,
		response_data TEXT,
		status_code INT,
		latency BIGINT,
		error_message TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	-- System configuration
	CREATE TABLE IF NOT EXISTS system_config (
		id SERIAL PRIMARY KEY,
		system_type VARCHAR(50) NOT NULL UNIQUE,
		host VARCHAR(255) NOT NULL,
		port INT NOT NULL,
		connection_type VARCHAR(50),
		max_retries INT DEFAULT 3,
		timeout INT DEFAULT 30,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	-- Request metadata for analytics
	CREATE TABLE IF NOT EXISTS request_metadata (
		id BIGSERIAL PRIMARY KEY,
		system_type VARCHAR(50) NOT NULL,
		operation VARCHAR(255) NOT NULL,
		cache_hit BOOLEAN DEFAULT FALSE,
		response_time BIGINT,
		timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	-- Create indexes for performance
	CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON audit_logs(user_id);
	CREATE INDEX IF NOT EXISTS idx_audit_logs_system_type ON audit_logs(system_type);
	CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at);
	CREATE INDEX IF NOT EXISTS idx_user_credentials_user_id ON user_credentials(user_id);
	CREATE INDEX IF NOT EXISTS idx_request_metadata_timestamp ON request_metadata(timestamp);
	`

	_, err := d.Exec(schema)
	if err != nil {
		return fmt.Errorf("failed to initialize schema: %w", err)
	}

	return nil
}
