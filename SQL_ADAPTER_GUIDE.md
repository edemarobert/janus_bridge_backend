# SQL Adapter Implementation Guide

## Overview

The SQL Adapter (`internal/adapters/sql.go`) enables Janus Bridge to communicate with legacy SQL databases including:
- **Oracle 9i** and later
- **Microsoft SQL Server 2000+**
- **IBM DB2**
- **PostgreSQL**
- **MySQL**

## Supported Operations

### 1. SELECT (Query)
Retrieve data from legacy databases with filtering and sorting.

**JSON Request Payload:**
```json
{
  "operation": "SELECT",
  "table": "EMPLOYEES",
  "columns": "ID, NAME, SALARY",
  "where": "DEPARTMENT = 'SALES'",
  "order_by": "SALARY DESC",
  "limit": 100
}
```

**Response:**
```json
{
  "success": true,
  "data": {
    "records": [
      {"ID": 1, "NAME": "John Doe", "SALARY": 50000},
      {"ID": 2, "NAME": "Jane Smith", "SALARY": 55000}
    ],
    "record_count": 2,
    "columns": ["ID", "NAME", "SALARY"]
  }
}
```

### 2. INSERT (Create)
Add new records to legacy tables.

**JSON Request Payload:**
```json
{
  "operation": "INSERT",
  "table": "EMPLOYEES",
  "values": {
    "ID": 123,
    "NAME": "Robert Johnson",
    "DEPARTMENT": "HR",
    "SALARY": 45000
  }
}
```

### 3. UPDATE (Modify)
Modify existing records in legacy tables.

**JSON Request Payload:**
```json
{
  "operation": "UPDATE",
  "table": "EMPLOYEES",
  "values": {
    "SALARY": 60000,
    "DEPARTMENT": "MANAGEMENT"
  },
  "where": "ID = 123"
}
```

### 4. DELETE (Remove)
Delete records from legacy tables.

**JSON Request Payload:**
```json
{
  "operation": "DELETE",
  "table": "EMPLOYEES",
  "where": "ID = 123"
}
```

## Configuration by Database Type

### Oracle 9i/10g/11g

**Connection String Format:**
```
user/password@host:port/database
```

**Example Configuration:**
```bash
./janus-gateway \
  --port 8080 \
  --db-driver oracle \
  --db-connection "payroll_user/SecurePass123@legacy-oracle.example.com:1521/PROD"
```

**Health Check Query:**
```sql
SELECT 1 FROM dual
```

**Placeholder Style:** `:1, :2, :3`

### Microsoft SQL Server

**Connection String Format:**
```
sqlserver://user:password@host:port?database=dbname
```

**Example Configuration:**
```bash
./janus-gateway \
  --db-driver sqlserver \
  --db-connection "sqlserver://sa:Password@legacy-mssql.example.com:1433?database=Payroll"
```

**Health Check Query:**
```sql
SELECT 1
```

**Placeholder Style:** `?`

### IBM DB2

**Connection String Format:**
```
user:password@host:port/database
```

**Example Configuration:**
```bash
./janus-gateway \
  --db-driver db2 \
  --db-connection "user:pass@legacy-db2.example.com:50000/PAYROLL"
```

**Health Check Query:**
```sql
SELECT 1 FROM SYSIBM.SYSDUMMY1
```

**Placeholder Style:** `?`

### PostgreSQL

**Connection String Format:**
```
postgresql://user:password@host:port/database
```

**Example Configuration:**
```bash
./janus-gateway \
  --db-driver postgres \
  --db-connection "postgresql://app_user:pass@legacy-pg.example.com:5432/payroll"
```

**Health Check Query:**
```sql
SELECT 1
```

**Placeholder Style:** `$1, $2, $3`

## Advanced Usage Examples

### Example 1: Oracle Sales Data Query

**Request:**
```bash
curl -X POST http://localhost:8080/api/execute \
  -H "Authorization: Bearer eyJ..." \
  -H "Content-Type: application/json" \
  -d '{
    "operation": "SELECT",
    "table": "SALES_ORDERS",
    "columns": "ORDER_ID, CUSTOMER_NAME, ORDER_DATE, TOTAL_AMOUNT",
    "where": "ORDER_DATE >= to_date('"'"'2024-01-01'"'"', '"'"'YYYY-MM-DD'"'"')",
    "order_by": "ORDER_DATE DESC",
    "limit": 50
  }'
```

**Response:**
```json
{
  "success": true,
  "data": {
    "records": [
      {
        "ORDER_ID": "ORD-2024-0001",
        "CUSTOMER_NAME": "Acme Corp",
        "ORDER_DATE": "2024-03-15",
        "TOTAL_AMOUNT": 125000.00
      }
    ],
    "record_count": 1,
    "columns": ["ORDER_ID", "CUSTOMER_NAME", "ORDER_DATE", "TOTAL_AMOUNT"]
  },
  "executed_at": "2024-03-05T10:30:45Z",
  "latency": "234ms"
}
```

### Example 2: SQL Server Employee Update

**Request:**
```bash
curl -X POST http://localhost:8080/api/execute \
  -H "Authorization: Bearer eyJ..." \
  -H "Content-Type: application/json" \
  -d '{
    "operation": "UPDATE",
    "table": "[HR].[EMPLOYEES]",
    "values": {
      "DEPARTMENT": "Engineering",
      "SALARY": 75000,
      "LAST_UPDATED": "2024-03-05 10:30:00"
    },
    "where": "EMPLOYEE_ID = 42"
  }'
```

### Example 3: Batch Insert - DB2

**Request:**
```bash
# Insert single record (supports multiple via loop)
curl -X POST http://localhost:8080/api/execute \
  -H "Authorization: Bearer eyJ..." \
  -H "Content-Type: application/json" \
  -d '{
    "operation": "INSERT",
    "table": "INVENTORY",
    "values": {
      "ITEM_CODE": "SKU-2024-001",
      "DESCRIPTION": "Widget Type A",
      "QUANTITY": 1000,
      "UNIT_PRICE": 12.50,
      "LAST_STOCK_CHECK": "2024-03-05"
    }
  }'
```

## Error Handling

### Connection Failures
```json
{
  "success": false,
  "error": "health check failed: database query returned error - connection refused"
}
```

### Query Execution Errors
```json
{
  "success": false,
  "error": "failed to execute query after 3 retries: syntax error near 'SELECT'"
}
```

### Schema/Table Not Found
```json
{
  "success": false,
  "error": "failed to execute query after 3 retries: table or view does not exist"
}
```

## Performance Characteristics

### Retry Logic
- **Attempts:** 3 retries on failure
- **Backoff:** Exponential (100ms, 200ms, 300ms)
- **Total Max Wait:** 600ms per request

### Connection Pooling
- **Max Open Connections:** 25
- **Idle Connections:** 5
- **Connection Lifetime:** 5 minutes
- **Timeout per Query:** 5 seconds (default)

### Cache Integration
All SQL queries are cached via Redis with 5-minute TTL by default:
```json
{
  "cache_key": "sql:EMPLOYEES:SELECT:all",
  "cached": true,
  "latency": "2ms"
}
```

## Monitoring & Observability

### Metrics Tracked

1. **Request Count** (`sql_requests_total`)
   - Labeled by database type (oracle, mssql, db2, postgres)
   - Labeled by operation type (SELECT, INSERT, UPDATE, DELETE)

2. **Latency** (`sql_latency_seconds`)
   - Histogram with percentiles (p50, p95, p99)
   - Tracked by database type

3. **Errors** (`sql_errors_total`)
   - Connection failures
   - Query execution errors
   - Timeout errors

### Distributed Tracing

Each SQL operation creates an OpenTelemetry span with:
- Operation type
- Table name
- Query execution time
- Result row count
- Error details (if any)

**Example trace context:**
```
Span: sql.execute
├─ Attributes:
│  ├─ db.system: oracle
│  ├─ db.name: PROD
│  ├─ db.operation: SELECT
│  ├─ db.sql.table: EMPLOYEES
│  ├─ db.execution_time_ms: 234
│  └─ db.result_rows: 42
└─ Events:
   └─ connection_acquired (123ms)
   └─ query_executed (234ms)
```

## Troubleshooting

### Issue: "connection refused" at startup

**Cause:** Database server not accessible

**Solution:**
```bash
# Test connectivity
telnet legacy-oracle.example.com 1521

# Check firewall rules
netstat -an | grep LISTEN

# Verify connection string format
echo $DB_CONNECTION_STRING
```

### Issue: "ORA-01017: invalid username/password"

**Cause:** Incorrect credentials

**Solution:**
```bash
# Test with sqlplus
sqlplus username/password@host:port/db

# Verify credentials in Kubernetes Secret
kubectl get secret janus-db-config -o yaml
```

### Issue: "Table does not exist" on legacy system

**Cause:** Table name or schema mismatch

**Solution:**
```sql
-- Verify table exists
SELECT * FROM USER_TABLES WHERE TABLE_NAME='EMPLOYEES';
-- or
SELECT * FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_NAME='EMPLOYEES';

-- Check schema prefix requirement
SELECT * FROM SCHEMA.TABLE_NAME;
```

### Issue: Slow queries returning timeout

**Cause:** Long-running queries or network latency

**Solution:**
```go
// In cmd/server/main.go, adjust timeout:
sqlAdapter := adapters.NewSQLAdapter("oracle", "...", 10*time.Second) // Increase from 5s

// Or create index on frequently-queried columns:
CREATE INDEX idx_employees_dept ON EMPLOYEES(DEPARTMENT);
```

## Security Considerations

1. **SQL Injection Protection**
   - All queries use parameterized statements
   - No string concatenation in query building
   - Endpoint validation upstream (JWT, throttling)

2. **Credential Management**
   - Store connection strings in Kubernetes Secrets
   - Rotate passwords regularly (30-day policy)
   - Never log connection strings or sensitive data

3. **Access Control**
   - Create dedicated read-only users for SELECT operations
   - Use role-based database accounts for INSERT/UPDATE/DELETE
   - Enable database auditing for legacy systems

4. **Encryption**
   - Use TLS for connections to modern databases
   - Enable SSL/TLS for Oracle and SQL Server
   - Encrypt credentials in transit and at rest

## Testing

### Unit Test Example
```go
func TestSQLAdapter_Execute_Select(t *testing.T) {
    adapter := adapters.NewSQLAdapter("postgres", 
        "postgresql://test:test@localhost:5432/testdb",
        5*time.Second)
    
    ctx := context.Background()
    err := adapter.Connect(ctx)
    require.NoError(t, err)
    defer adapter.Disconnect()
    
    req := &adapters.ExecutionRequest{
        Operation: "SELECT",
        Payload: map[string]interface{}{
            "table": "test_table",
            "columns": "*",
            "limit": 10,
        },
    }
    
    resp, err := adapter.Execute(ctx, req)
    require.NoError(t, err)
    require.True(t, resp.Success)
    require.NotNil(t, resp.Data)
}
```

### Integration Testing
```bash
# Start Docker Compose stack
docker-compose up -d

# Run integration tests
go test -tags integration ./internal/adapters -v -run TestSQL
```

## Next Steps

1. **Configure your specific database connection strings** in `docker-compose.yml` or Kubernetes ConfigMap
2. **Create test queries** in your database to verify format compatibility
3. **Set up monitoring dashboards** in Prometheus/Grafana
4. **Enable database auditing** for compliance
5. **Implement custom translators** if your legacy format differs from standard SQL

