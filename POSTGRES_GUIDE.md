# PostgreSQL Integration Guide

## Overview

Janus Bridge now integrates PostgreSQL as its primary persistent database, working alongside Redis for caching.

**Architecture:**
```
Modern Client Request
    ↓
Janus Gateway (HTTP/REST)
    ↓
JWT Validation + Claims Mapping (uses PostgreSQL)
    ↓
Cache Check (Redis)
    ├─ HIT: Return cached data
    └─ MISS:
        ├─ Query legacy system
        ├─ Log to PostgreSQL (audit trail)
        ├─ Cache in Redis
        └─ Return response
```

## Database Schema

PostgreSQL stores the following tables:

### 1. `user_credentials`
Maps modern users to legacy system credentials.

```sql
CREATE TABLE user_credentials (
    id SERIAL PRIMARY KEY,
    user_id VARCHAR(255) NOT NULL,
    system_type VARCHAR(50) NOT NULL,
    legacy_username VARCHAR(255) NOT NULL,
    legacy_password VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(user_id, system_type)
);
```

**Use Case**: When user `john.doe` requests data from the `mainframe` system, this table maps their modern user ID to their legacy credentials (`JDOE` on CICS).

### 2. `audit_logs`
Complete audit trail of all legacy system interactions.

```sql
CREATE TABLE audit_logs (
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
```

**Use Case**: Compliance, troubleshooting, and analytics. Track every request to every legacy system.

### 3. `system_config`
Configuration for each legacy backend.

```sql
CREATE TABLE system_config (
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
```

**Use Case**: Centralized configuration management for all legacy systems without code changes.

### 4. `request_metadata`
Performance analytics and usage patterns.

```sql
CREATE TABLE request_metadata (
    id BIGSERIAL PRIMARY KEY,
    system_type VARCHAR(50) NOT NULL,
    operation VARCHAR(255) NOT NULL,
    cache_hit BOOLEAN DEFAULT FALSE,
    response_time BIGINT,
    timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

**Use Case**: Identify slow operations, cache effectiveness, and usage trends.

## Running with PostgreSQL

### Option 1: Docker Compose (Recommended)

```bash
cd janus_gateway
docker-compose up -d
```

This starts:
- PostgreSQL (`postgres:15-alpine` on port 5432)
- Redis (`redis:7-alpine` on port 6379)
- Jaeger (tracing on port 16686)
- Prometheus (metrics on port 9090)
- Janus Gateway (on port 8080)

Default PostgreSQL credentials:
- User: `postgres`
- Password: `postgres`
- Database: `janus_bridge`

### Option 2: Standalone PostgreSQL

If PostgreSQL is already running:

```bash
cd janus_gateway

go run ./cmd/server \
  -port 8080 \
  -redis localhost:6379 \
  -db-host localhost \
  -db-port 5432 \
  -db-user postgres \
  -db-password postgres \
  -db-name janus_bridge \
  -jwt-secret your-secret-key \
  -mainframe-host legacy.internal
```

### Option 3: Kubernetes Deployment

Update `k8s/01-configmap.yaml` with PostgreSQL credentials:

```yaml
data:
  DB_HOST: "postgres.default.svc.cluster.local"
  DB_PORT: "5432"
  DB_USER: "postgres"
  DB_PASSWORD: "postgres"
  DB_NAME: "janus_bridge"
```

Then deploy:

```bash
kubectl apply -f k8s/
```

## Database Operations

### Sample: Add User Credentials

```sql
INSERT INTO user_credentials (user_id, system_type, legacy_username, legacy_password)
VALUES ('john.doe@company.com', 'mainframe', 'JDOE', 'secret123');
```

### Sample: Query Audit Logs

```sql
-- Get all requests from a user
SELECT user_id, system_type, operation, latency, error_message, created_at
FROM audit_logs
WHERE user_id = 'john.doe@company.com'
ORDER BY created_at DESC
LIMIT 100;

-- Get slow operations (latency > 500ms)
SELECT system_type, operation, AVG(latency) as avg_latency, COUNT(*) as request_count
FROM audit_logs
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY system_type, operation
HAVING AVG(latency) > 500
ORDER BY avg_latency DESC;

-- Get cache effectiveness per system
SELECT system_type, 
       COUNT(*) as total_requests,
       SUM(CASE WHEN cache_hit THEN 1 ELSE 0 END) as cache_hits,
       ROUND(100.0 * SUM(CASE WHEN cache_hit THEN 1 ELSE 0 END) / COUNT(*), 2) as hit_ratio
FROM request_metadata
WHERE timestamp > NOW() - INTERVAL '1 day'
GROUP BY system_type;
```

### Sample: Configure a Legacy System

```sql
INSERT INTO system_config (system_type, host, port, connection_type, max_retries, timeout)
VALUES ('mainframe', 'mainframe.internal', 20000, 'ssh', 3, 30)
ON CONFLICT (system_type) DO UPDATE SET
   host = 'mainframe.internal',
   port = 20000;
```

## Key Features

✅ **Automatic Schema Initialization**
- Tables created automatically on first run
- Indexes created for performance
- No manual migration required

✅ **Connection Pooling**
- Max 25 open connections
- Max 5 idle connections
- 5-minute connection lifetime

✅ **Audit Trail**
- Every request logged automatically
- Request payload + response data stored
- Latency and error tracking

✅ **Concurrent Logging**
- Async audit logging (doesn't block requests)
- Non-blocking database writes
- Graceful error handling

## Configuration Reference

| Flag | Env Var | Default | Purpose |
|------|---------|---------|---------|
| `-db-host` | `DB_HOST` | `localhost` | PostgreSQL host |
| `-db-port` | `DB_PORT` | `5432` | PostgreSQL port |
| `-db-user` | `DB_USER` | `postgres` | PostgreSQL user |
| `-db-password` | `DB_PASSWORD` | `postgres` | PostgreSQL password |
| `-db-name` | `DB_NAME` | `janus_bridge` | Database name |

## Monitoring PostgreSQL

### Check Connection Status

```bash
# Connect to database
psql -U postgres -d janus_bridge -h localhost

# Inside psql:
\dt                    -- List tables
SELECT COUNT(*) FROM audit_logs;  -- Check audit logs
SELECT current_database();  -- Check current database
```

### Monitor Performance

```sql
-- Active connections
SELECT pid, usename, application_name, state 
FROM pg_stat_activity;

-- Slow queries
SELECT query, mean_exec_time, calls 
FROM pg_stat_statements 
ORDER BY mean_exec_time DESC 
LIMIT 10;

-- Table sizes
SELECT schemaname, tablename, pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) as size
FROM pg_tables
WHERE schemaname NOT IN ('pg_catalog', 'information_schema')
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;
```

## Backup & Recovery

### Backup PostgreSQL

```bash
# Full database backup
pg_dump -U postgres -d janus_bridge > janus_bridge_backup.sql

# Compressed backup
pg_dump -U postgres -d janus_bridge | gzip > janus_bridge_backup.sql.gz
```

### Restore from Backup

```bash
# Restore from backup
psql -U postgres -d janus_bridge < janus_bridge_backup.sql

# Restore from compressed backup
gunzip -c janus_bridge_backup.sql.gz | psql -U postgres -d janus_bridge
```

### Docker Backup

```bash
# Backup Docker PostgreSQL container
docker exec janus-postgres pg_dump -U postgres janus_bridge > backup.sql

# Restore to Docker container
cat backup.sql | docker exec -i janus-postgres psql -U postgres -d janus_bridge
```

## Troubleshooting

### Connection Refused
```
Error: "connection refused"
```
**Solution**: Ensure PostgreSQL is running and accessible on configured host/port.

```bash
# Test connection
psql -U postgres -h localhost -d janus_bridge
```

### Schema Already Exists
Database tables are only created if they don't exist. This is safe to run multiple times.

### Performance Issues

If queries are slow:

1. Check table sizes:
```sql
SELECT schemaname, tablename, pg_total_relation_size(schemaname||'.'||tablename) as size
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY size DESC;
```

2. Analyze tables (update statistics):
```sql
ANALYZE;
```

3. Archive old audit logs:
```sql
-- Move old logs to archive table
INSERT INTO audit_logs_archive
SELECT * FROM audit_logs WHERE created_at < NOW() - INTERVAL '90 days';

DELETE FROM audit_logs WHERE created_at < NOW() - INTERVAL '90 days';
```

## Next Steps

- [ ] Implement user credentials mapping in handler
- [ ] Add request body/response logging
- [ ] Create analytics dashboard queries
- [ ] Implement log rotation/archival
- [ ] Add read replicas for scaling
- [ ] Implement connection pooling with pgBouncer

---

For questions or issues, check the main README.md or ARCHITECTURE.md.
