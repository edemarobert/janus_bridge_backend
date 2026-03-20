package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

// SQLAdapter handles communication with legacy SQL databases (Oracle 9i, SQL Server, DB2, PostgreSQL)
type SQLAdapter struct {
	connectionString string
	driver           string
	timeout          time.Duration
	connected        bool
	db               *sql.DB
	maxRetries       int
}

// QueryTemplate represents a parameterized SQL query
type QueryTemplate struct {
	Query     string
	Params    []interface{}
	QueryType string // SELECT, INSERT, UPDATE, DELETE
	TableName string
}

// NewSQLAdapter creates a new SQL adapter
func NewSQLAdapter(driver, connectionString string, timeout time.Duration) *SQLAdapter {
	return &SQLAdapter{
		driver:           driver,
		connectionString: connectionString,
		timeout:          timeout,
		maxRetries:       3,
	}
}

// Connect establishes a connection to the database
func (sa *SQLAdapter) Connect(ctx context.Context) error {
	db, err := sql.Open(sa.driver, sa.connectionString)
	if err != nil {
		return fmt.Errorf("failed to open database connection: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Test connection
	ctx2, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	err = db.PingContext(ctx2)
	if err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	sa.db = db
	sa.connected = true
	return nil
}

// Disconnect closes the database connection
func (sa *SQLAdapter) Disconnect() error {
	if sa.db != nil {
		sa.connected = false
		return sa.db.Close()
	}
	return nil
}

// Execute implements LegacyExecutor for SQL systems
func (sa *SQLAdapter) Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResponse, error) {
	start := time.Now()

	if !sa.connected {
		if err := sa.Connect(ctx); err != nil {
			return nil, fmt.Errorf("cannot execute: not connected - %w", err)
		}
	}

	// 1. Convert JSON payload to SQL query
	queryTemplate, err := sa.payloadToSQL(req.Operation, req.Payload)
	if err != nil {
		return nil, fmt.Errorf("failed to build SQL query: %w", err)
	}

	// 2. Execute query with retry logic
	var rows *sql.Rows
	for attempt := 0; attempt < sa.maxRetries; attempt++ {
		rows, err = sa.db.QueryContext(ctx, queryTemplate.Query, queryTemplate.Params...)
		if err == nil {
			break
		}
		if attempt < sa.maxRetries-1 {
			time.Sleep(time.Duration((attempt+1)*100) * time.Millisecond)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to execute query after %d retries: %w", sa.maxRetries, err)
	}
	defer rows.Close()

	// 3. Convert result set to JSON
	data, err := sa.resultToJSON(rows)
	if err != nil {
		return nil, fmt.Errorf("failed to parse result set: %w", err)
	}

	resp := &ExecutionResponse{
		Success:    true,
		Data:       data,
		ExecutedAt: time.Now(),
		Latency:    time.Since(start),
	}

	return resp, nil
}

// payloadToSQL converts JSON payload to parameterized SQL query
func (sa *SQLAdapter) payloadToSQL(operation string, payload map[string]interface{}) (*QueryTemplate, error) {
	// Determine query type from operation
	opUpper := strings.ToUpper(operation)
	var queryType string

	if strings.HasPrefix(opUpper, "SELECT") || strings.HasPrefix(opUpper, "QUERY") {
		queryType = "SELECT"
	} else if strings.HasPrefix(opUpper, "INSERT") || strings.HasPrefix(opUpper, "CREATE") {
		queryType = "INSERT"
	} else if strings.HasPrefix(opUpper, "UPDATE") || strings.HasPrefix(opUpper, "MODIFY") {
		queryType = "UPDATE"
	} else if strings.HasPrefix(opUpper, "DELETE") {
		queryType = "DELETE"
	} else {
		queryType = "SELECT"
	}

	template := &QueryTemplate{
		QueryType: queryType,
	}

	// Extract table name and build query
	tableName, ok := payload["table"].(string)
	if !ok {
		return nil, fmt.Errorf("table name not specified in payload")
	}

	template.TableName = tableName
	template.Params = []interface{}{}

	switch queryType {
	case "SELECT":
		template.Query = sa.buildSelectQuery(tableName, payload)

	case "INSERT":
		query, params := sa.buildInsertQuery(tableName, payload)
		template.Query = query
		template.Params = params

	case "UPDATE":
		query, params := sa.buildUpdateQuery(tableName, payload)
		template.Query = query
		template.Params = params

	case "DELETE":
		query, params := sa.buildDeleteQuery(tableName, payload)
		template.Query = query
		template.Params = params
	}

	return template, nil
}

// buildSelectQuery builds a SELECT query from payload
func (sa *SQLAdapter) buildSelectQuery(tableName string, payload map[string]interface{}) string {
	// Extract columns to select
	var columns string
	if cols, ok := payload["columns"]; ok {
		if colsStr, ok := cols.(string); ok {
			columns = colsStr
		} else {
			columns = "*"
		}
	} else {
		columns = "*"
	}

	// Build basic query
	query := fmt.Sprintf("SELECT %s FROM %s", columns, tableName)

	// Add WHERE clause if conditions provided
	if where, ok := payload["where"].(string); ok && where != "" {
		query += fmt.Sprintf(" WHERE %s", where)
	}

	// Add ORDER BY if specified
	if orderBy, ok := payload["order_by"].(string); ok && orderBy != "" {
		query += fmt.Sprintf(" ORDER BY %s", orderBy)
	}

	// Add LIMIT if specified
	if limit, ok := payload["limit"].(float64); ok {
		query += fmt.Sprintf(" LIMIT %d", int(limit))
	}

	return query
}

// buildInsertQuery builds an INSERT query from payload
func (sa *SQLAdapter) buildInsertQuery(tableName string, payload map[string]interface{}) (string, []interface{}) {
	var columns []string
	var params []interface{}
	var placeholders []string

	// Extract values
	if values, ok := payload["values"].(map[string]interface{}); ok {
		for col, val := range values {
			columns = append(columns, col)
			params = append(params, val)

			// Use different placeholders based on driver
			switch sa.driver {
			case "postgres":
				placeholders = append(placeholders, fmt.Sprintf("$%d", len(params)))
			case "oracle":
				placeholders = append(placeholders, fmt.Sprintf(":%d", len(params)))
			default: // SQL Server, MySQL
				placeholders = append(placeholders, "?")
			}
		}
	}

	if len(columns) == 0 {
		return "", []interface{}{}
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		tableName,
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "),
	)

	return query, params
}

// buildUpdateQuery builds an UPDATE query from payload
func (sa *SQLAdapter) buildUpdateQuery(tableName string, payload map[string]interface{}) (string, []interface{}) {
	var setClauses []string
	var params []interface{}
	paramIndex := 1

	// Extract values to update
	if values, ok := payload["values"].(map[string]interface{}); ok {
		for col, val := range values {
			var placeholder string
			switch sa.driver {
			case "postgres":
				placeholder = fmt.Sprintf("$%d", paramIndex)
			case "oracle":
				placeholder = fmt.Sprintf(":%d", paramIndex)
			default:
				placeholder = "?"
			}
			setClauses = append(setClauses, fmt.Sprintf("%s = %s", col, placeholder))
			params = append(params, val)
			paramIndex++
		}
	}

	if len(setClauses) == 0 {
		return "", []interface{}{}
	}

	query := fmt.Sprintf("UPDATE %s SET %s", tableName, strings.Join(setClauses, ", "))

	// Add WHERE clause
	if where, ok := payload["where"].(string); ok && where != "" {
		query += fmt.Sprintf(" WHERE %s", where)
	}

	return query, params
}

// buildDeleteQuery builds a DELETE query from payload
func (sa *SQLAdapter) buildDeleteQuery(tableName string, payload map[string]interface{}) (string, []interface{}) {
	query := fmt.Sprintf("DELETE FROM %s", tableName)

	var params []interface{}
	if where, ok := payload["where"].(string); ok && where != "" {
		query += fmt.Sprintf(" WHERE %s", where)
	}

	return query, params
}

// resultToJSON converts database result set to JSON
func (sa *SQLAdapter) resultToJSON(rows *sql.Rows) (map[string]interface{}, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	// Create a map to hold column values
	var records []map[string]interface{}

	for rows.Next() {
		// Create a slice of interface{} to hold values
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}

		// Scan row into value pointers
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Convert values to JSON-friendly types
		record := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]

			// Convert byte arrays to strings
			if b, ok := val.([]byte); ok {
				record[col] = string(b)
			} else {
				record[col] = val
			}
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	// Return result as map with records array
	result := map[string]interface{}{
		"records":      records,
		"record_count": len(records),
		"columns":      columns,
	}

	return result, nil
}

// HealthCheck verifies connectivity to the database
func (sa *SQLAdapter) HealthCheck(ctx context.Context) error {
	if !sa.connected {
		if err := sa.Connect(ctx); err != nil {
			return fmt.Errorf("health check failed: %w", err)
		}
	}

	// Perform a simple query to verify connection
	ctx2, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var result int
	query := "SELECT 1"

	// Adjust query based on driver
	switch sa.driver {
	case "oracle":
		query = "SELECT 1 FROM dual"
	}

	err := sa.db.QueryRowContext(ctx2, query).Scan(&result)
	if err != nil {
		sa.connected = false
		return fmt.Errorf("health check failed: database query returned error - %w", err)
	}

	sa.connected = true
	return nil
}

// Supports returns whether this adapter handles SQL systems
func (sa *SQLAdapter) Supports(systemType string) bool {
	return systemType == "sql" || systemType == "oracle" || systemType == "mssql" || systemType == "db2" || systemType == "postgres"
}
