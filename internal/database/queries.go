package database

import (
	"context"
	"fmt"
	"time"
)

// GetUserCredentials retrieves legacy credentials for a user and system
func (d *Database) GetUserCredentials(ctx context.Context, userID, systemType string) (*UserCredential, error) {
	var cred UserCredential

	err := d.QueryRowContext(
		ctx,
		`SELECT id, user_id, system_type, legacy_username, legacy_password, created_at, updated_at
		 FROM user_credentials WHERE user_id = $1 AND system_type = $2`,
		userID, systemType,
	).Scan(&cred.ID, &cred.UserID, &cred.SystemType, &cred.LegacyUsername, &cred.LegacyPassword, &cred.CreatedAt, &cred.UpdatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to query user credentials: %w", err)
	}

	return &cred, nil
}

// SaveUserCredentials saves or updates user credentials
func (d *Database) SaveUserCredentials(ctx context.Context, cred *UserCredential) error {
	_, err := d.ExecContext(
		ctx,
		`INSERT INTO user_credentials (user_id, system_type, legacy_username, legacy_password, updated_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, system_type) DO UPDATE SET
		 legacy_username = $3, legacy_password = $4, updated_at = $5`,
		cred.UserID, cred.SystemType, cred.LegacyUsername, cred.LegacyPassword, time.Now(),
	)

	if err != nil {
		return fmt.Errorf("failed to save user credentials: %w", err)
	}

	return nil
}

// LogAudit logs a request/response to the audit trail
func (d *Database) LogAudit(ctx context.Context, log *AuditLog) error {
	_, err := d.ExecContext(
		ctx,
		`INSERT INTO audit_logs (user_id, system_type, operation, request_payload, response_data, status_code, latency, error_message)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		log.UserID, log.SystemType, log.Operation, log.RequestPayload, log.ResponseData,
		log.StatusCode, log.Latency, log.ErrorMessage,
	)

	if err != nil {
		return fmt.Errorf("failed to log audit: %w", err)
	}

	return nil
}

// GetSystemConfig retrieves configuration for a legacy system
func (d *Database) GetSystemConfig(ctx context.Context, systemType string) (*SystemConfig, error) {
	var cfg SystemConfig

	err := d.QueryRowContext(
		ctx,
		`SELECT id, system_type, host, port, connection_type, max_retries, timeout, created_at, updated_at
		 FROM system_config WHERE system_type = $1`,
		systemType,
	).Scan(&cfg.ID, &cfg.SystemType, &cfg.Host, &cfg.Port, &cfg.ConnectionType, &cfg.MaxRetries, &cfg.Timeout, &cfg.CreatedAt, &cfg.UpdatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to query system config: %w", err)
	}

	return &cfg, nil
}

// SaveSystemConfig saves system configuration
func (d *Database) SaveSystemConfig(ctx context.Context, cfg *SystemConfig) error {
	_, err := d.ExecContext(
		ctx,
		`INSERT INTO system_config (system_type, host, port, connection_type, max_retries, timeout, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (system_type) DO UPDATE SET
		 host = $2, port = $3, connection_type = $4, max_retries = $5, timeout = $6, updated_at = $7`,
		cfg.SystemType, cfg.Host, cfg.Port, cfg.ConnectionType, cfg.MaxRetries, cfg.Timeout, time.Now(),
	)

	if err != nil {
		return fmt.Errorf("failed to save system config: %w", err)
	}

	return nil
}

// LogRequestMetadata logs request performance metrics
func (d *Database) LogRequestMetadata(ctx context.Context, meta *RequestMetadata) error {
	_, err := d.ExecContext(
		ctx,
		`INSERT INTO request_metadata (system_type, operation, cache_hit, response_time)
		 VALUES ($1, $2, $3, $4)`,
		meta.SystemType, meta.Operation, meta.CacheHit, meta.ResponseTime,
	)

	if err != nil {
		return fmt.Errorf("failed to log request metadata: %w", err)
	}

	return nil
}

// GetAuditLogs retrieves audit logs for a user
func (d *Database) GetAuditLogs(ctx context.Context, userID string, limit int) ([]*AuditLog, error) {
	rows, err := d.QueryContext(
		ctx,
		`SELECT id, user_id, system_type, operation, request_payload, response_data, status_code, latency, error_message, created_at
		 FROM audit_logs WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit logs: %w", err)
	}
	defer rows.Close()

	var logs []*AuditLog
	for rows.Next() {
		var log AuditLog
		if err := rows.Scan(&log.ID, &log.UserID, &log.SystemType, &log.Operation, &log.RequestPayload,
			&log.ResponseData, &log.StatusCode, &log.Latency, &log.ErrorMessage, &log.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan audit log: %w", err)
		}
		logs = append(logs, &log)
	}

	return logs, nil
}
