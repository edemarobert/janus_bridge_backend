package translator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Translator converts between modern JSON and legacy system formats
type Translator struct{}

// CobolField defines a fixed-width COBOL field
type CobolField struct {
	Name     string
	Position int
	Length   int
	Type     string // "CHAR", "NUMERIC", "DATE"
	Format   string // "YYYYMMDD" for dates, "-" for numeric
}

// SQLQueryDef defines an SQL query template
type SQLQueryDef struct {
	QueryType string // SELECT, INSERT, UPDATE, DELETE
	Table     string
	Columns   []string
	Values    map[string]interface{}
	Where     string
}

// TerminalScreen represents terminal screen structure
type TerminalScreen struct {
	ScreenID    string
	Title       string
	Fields      []TerminalField
	MenuOptions []TerminalMenuOption
	Commands    []string
}

// TerminalField represents a terminal input field
type TerminalField struct {
	Name      string
	Row       int
	Col       int
	Length    int
	InputType string // "text", "numeric", "date", "choice"
	Prompt    string
	Required  bool
}

// TerminalMenuOption represents a menu selection
type TerminalMenuOption struct {
	Key   string
	Label string
	Value string
}

// NewTranslator creates a new translator
func NewTranslator() *Translator {
	return &Translator{}
}

// ToLegacyFormat converts modern JSON to legacy format
func (t *Translator) ToLegacyFormat(systemType string, data map[string]interface{}) (interface{}, error) {
	switch systemType {
	case "mainframe", "cobol":
		return t.toCobolFormat(data)
	case "sql", "oracle", "mssql":
		return t.toSQLFormat(data)
	case "terminal", "legacy_app":
		return t.toTerminalFormat(data)
	default:
		return nil, fmt.Errorf("unsupported system type: %s", systemType)
	}
}

// FromLegacyFormat converts legacy format back to modern JSON
func (t *Translator) FromLegacyFormat(systemType string, data interface{}) (map[string]interface{}, error) {
	switch systemType {
	case "mainframe", "cobol":
		return t.fromCobolFormat(data)
	case "sql", "oracle", "mssql":
		return t.fromSQLFormat(data)
	case "terminal", "legacy_app":
		return t.fromTerminalFormat(data)
	default:
		return nil, fmt.Errorf("unsupported system type: %s", systemType)
	}
}

// toCobolFormat converts JSON to fixed-width COBOL format
func (t *Translator) toCobolFormat(data map[string]interface{}) (interface{}, error) {
	// Define common COBOL record layout for legacy systems
	// Maps JSON fields to fixed-width positions

	var result strings.Builder

	// Build COBOL fixed-width record
	// Common pattern: [HEADER:10] [OPERATION:20] [DATA:variable]

	// Extract key fields
	operation := ""
	if op, ok := data["operation"].(string); ok {
		operation = op
	}

	// Pad operation to 20 characters
	operation = padString(operation, 20)
	result.WriteString(operation)

	// Extract and serialize payload fields
	if payload, ok := data["payload"].(map[string]interface{}); ok {
		// Recursively convert payload fields to COBOL format
		for value := range payload {
			// Convert value to string and pad based on common field widths
			strVal := fmt.Sprintf("%v", value)

			// Estimate field width: longer values get more space
			fieldWidth := len(strVal) + 10
			if fieldWidth > 100 {
				fieldWidth = 100
			}

			paddedVal := padString(strVal, fieldWidth)
			result.WriteString(paddedVal)
		}
	}

	// Return as byte array (COBOL binary record)
	return result.String(), nil
}

// fromCobolFormat converts fixed-width COBOL format to JSON
func (t *Translator) fromCobolFormat(data interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	switch v := data.(type) {
	case []byte:
		// Parse fixed-width COBOL record
		record := string(v)

		// Extract operation (first 20 chars)
		if len(record) >= 20 {
			operation := strings.TrimSpace(record[0:20])
			result["operation"] = operation

			// Remaining data as payload
			if len(record) > 20 {
				payload := strings.TrimSpace(record[20:])
				// Try to unmarshal as JSON, otherwise store as string
				payloadMap := make(map[string]interface{})
				if err := json.Unmarshal([]byte(payload), &payloadMap); err == nil {
					result["payload"] = payloadMap
				} else {
					result["payload"] = payload
				}
			}
		}

	case string:
		// Handle string input
		if len(v) >= 20 {
			operation := strings.TrimSpace(v[0:20])
			result["operation"] = operation
			if len(v) > 20 {
				payload := strings.TrimSpace(v[20:])
				payloadMap := make(map[string]interface{})
				if err := json.Unmarshal([]byte(payload), &payloadMap); err == nil {
					result["payload"] = payloadMap
				} else {
					result["payload"] = payload
				}
			}
		}

	default:
		// Fallback: try JSON marshal/unmarshal
		if bytes, err := json.Marshal(v); err == nil {
			json.Unmarshal(bytes, &result)
		}
	}

	return result, nil
}

// toSQLFormat converts JSON to SQL format (prepared statements)
func (t *Translator) toSQLFormat(data map[string]interface{}) (interface{}, error) {
	// Extract SQL query definition from JSON
	queryDef := &SQLQueryDef{}

	// Get operation type
	if op, ok := data["operation"].(string); ok {
		queryDef.QueryType = strings.ToUpper(op)
	} else {
		queryDef.QueryType = "SELECT"
	}

	// Get table name
	if table, ok := data["table"].(string); ok {
		queryDef.Table = table
	}

	// Get columns
	if cols, ok := data["columns"]; ok {
		switch c := cols.(type) {
		case string:
			// Parse comma-separated columns
			queryDef.Columns = strings.Split(c, ",")
			for i := range queryDef.Columns {
				queryDef.Columns[i] = strings.TrimSpace(queryDef.Columns[i])
			}
		case []interface{}:
			for _, col := range c {
				if colStr, ok := col.(string); ok {
					queryDef.Columns = append(queryDef.Columns, colStr)
				}
			}
		}
	}

	// Get values for INSERT/UPDATE
	if vals, ok := data["values"].(map[string]interface{}); ok {
		queryDef.Values = vals
	}

	// Get WHERE clause
	if where, ok := data["where"].(string); ok {
		queryDef.Where = where
	}

	// Build SQL query string
	var query strings.Builder

	switch queryDef.QueryType {
	case "SELECT":
		query.WriteString("SELECT ")
		if len(queryDef.Columns) > 0 {
			query.WriteString(strings.Join(queryDef.Columns, ", "))
		} else {
			query.WriteString("*")
		}
		query.WriteString(" FROM ")
		query.WriteString(queryDef.Table)
		if queryDef.Where != "" {
			query.WriteString(" WHERE ")
			query.WriteString(queryDef.Where)
		}

	case "INSERT":
		query.WriteString("INSERT INTO ")
		query.WriteString(queryDef.Table)

		if len(queryDef.Values) > 0 {
			var cols []string
			var placeholders []string
			paramIdx := 1

			for col := range queryDef.Values {
				cols = append(cols, col)
				placeholders = append(placeholders, fmt.Sprintf("$%d", paramIdx))
				paramIdx++
			}

			query.WriteString(" (")
			query.WriteString(strings.Join(cols, ", "))
			query.WriteString(") VALUES (")
			query.WriteString(strings.Join(placeholders, ", "))
			query.WriteString(")")
		}

	case "UPDATE":
		query.WriteString("UPDATE ")
		query.WriteString(queryDef.Table)
		query.WriteString(" SET ")

		var setClauses []string
		paramIdx := 1
		for col := range queryDef.Values {
			setClauses = append(setClauses, fmt.Sprintf("%s = $%d", col, paramIdx))
			paramIdx++
		}
		query.WriteString(strings.Join(setClauses, ", "))

		if queryDef.Where != "" {
			query.WriteString(" WHERE ")
			query.WriteString(queryDef.Where)
		}

	case "DELETE":
		query.WriteString("DELETE FROM ")
		query.WriteString(queryDef.Table)
		if queryDef.Where != "" {
			query.WriteString(" WHERE ")
			query.WriteString(queryDef.Where)
		}
	}

	return map[string]interface{}{
		"query":      query.String(),
		"query_type": queryDef.QueryType,
		"table":      queryDef.Table,
		"values":     queryDef.Values,
	}, nil
}

// fromSQLFormat converts SQL result set to JSON
func (t *Translator) fromSQLFormat(data interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	switch v := data.(type) {
	case map[string]interface{}:
		// Already in map format (from SQL adapter)
		return v, nil

	case []byte:
		// Try to unmarshal JSON result
		if err := json.Unmarshal(v, &result); err != nil {
			result["raw_data"] = string(v)
		}
		return result, nil

	case string:
		// Parse string result
		if err := json.Unmarshal([]byte(v), &result); err != nil {
			result["raw_data"] = v
		}
		return result, nil

	default:
		// Attempt JSON conversion
		if bytes, err := json.Marshal(v); err == nil {
			json.Unmarshal(bytes, &result)
		}
		return result, nil
	}
}

// toTerminalFormat converts JSON to terminal command format
func (t *Translator) toTerminalFormat(data map[string]interface{}) (interface{}, error) {
	var commands []string

	// Extract operation type
	operation := "DISPLAY"
	if op, ok := data["operation"].(string); ok {
		operation = strings.ToUpper(op)
	}

	// Build terminal commands based on operation
	switch operation {
	case "DISPLAY", "QUERY":
		// Generate menu display commands
		if payload, ok := data["payload"].(map[string]interface{}); ok {
			if screenID, ok := payload["screen_id"].(string); ok {
				commands = append(commands, "CLEAR")
				commands = append(commands, fmt.Sprintf("DISPLAY SCREEN=%s", screenID))
			}
		}

	case "ENTER", "SUBMIT":
		// Generate input submission commands
		if payload, ok := data["payload"].(map[string]interface{}); ok {
			if fields, ok := payload["fields"].(map[string]interface{}); ok {
				commands = append(commands, "CLEAR FIELDS")
				for fieldName, fieldValue := range fields {
					commands = append(commands, fmt.Sprintf("INPUT %s=%v", fieldName, fieldValue))
				}
			}
			commands = append(commands, "ENTER")
		}

	case "NAVIGATE":
		// Generate navigation commands
		if payload, ok := data["payload"].(map[string]interface{}); ok {
			if target, ok := payload["target"].(string); ok {
				commands = append(commands, fmt.Sprintf("PF %s", target))
			} else if row, ok := payload["row"].(float64); ok {
				commands = append(commands, fmt.Sprintf("GOTO %d", int(row)))
			}
		}

	case "MENU":
		// Generate menu selection commands
		if payload, ok := data["payload"].(map[string]interface{}); ok {
			if choice, ok := payload["choice"].(string); ok {
				commands = append(commands, fmt.Sprintf("SELECT %s", choice))
			}
		}
	}

	// Return as command script
	return map[string]interface{}{
		"commands":  commands,
		"operation": operation,
		"timestamp": time.Now().Format("2006-01-02T15:04:05Z"),
	}, nil
}

// fromTerminalFormat converts terminal output to JSON
func (t *Translator) fromTerminalFormat(data interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	switch v := data.(type) {
	case []byte:
		output := string(v)
		result = t.parseTerminalOutput(output)

	case string:
		result = t.parseTerminalOutput(v)

	default:
		// Attempt JSON conversion
		if bytes, err := json.Marshal(v); err == nil {
			json.Unmarshal(bytes, &result)
		}
	}

	return result, nil
}

// parseTerminalOutput parses terminal screen output
func (t *Translator) parseTerminalOutput(output string) map[string]interface{} {
	result := make(map[string]interface{})
	lines := strings.Split(output, "\n")

	var screenContent []string
	var errors []string
	var statusLine string

	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Check for error messages
		if strings.Contains(strings.ToUpper(line), "ERROR") ||
			strings.Contains(strings.ToUpper(line), "INVALID") {
			errors = append(errors, line)
		}

		// Check for status line (usually at bottom)
		if strings.HasPrefix(line, "***") || strings.HasPrefix(line, "===") {
			statusLine = line
			continue
		}

		// Collect screen content
		if len(line) > 0 {
			screenContent = append(screenContent, line)
		}
	}

	// Extract key-value pairs from screen content
	fields := make(map[string]interface{})
	for _, line := range screenContent {
		// Match patterns like "FIELD_NAME: VALUE"
		pattern := regexp.MustCompile(`^([A-Z_\d]+)\s*:\s*(.*)$`)
		if matches := pattern.FindStringSubmatch(line); len(matches) > 2 {
			fieldName := matches[1]
			fieldValue := strings.TrimSpace(matches[2])

			// Try to convert to appropriate type
			if val, err := parseValue(fieldValue); err == nil {
				fields[fieldName] = val
			} else {
				fields[fieldName] = fieldValue
			}
		}
	}

	result["fields"] = fields
	result["status"] = statusLine
	if len(errors) > 0 {
		result["errors"] = errors
	}
	result["raw_output"] = output
	result["parsed_at"] = time.Now().Format("2006-01-02T15:04:05Z")

	return result
}

// Helper functions

func padString(s string, width int) string {
	if len(s) >= width {
		return s[:width]
	}
	return s + strings.Repeat(" ", width-len(s))
}

func parseValue(s string) (interface{}, error) {
	s = strings.TrimSpace(s)

	// Try numeric
	if num, err := parseNumeric(s); err == nil {
		return num, nil
	}

	// Try date (YYYYMMDD or similar)
	if _, err := time.Parse("20060102", s); err == nil {
		return s, nil
	}

	// Return as string
	return s, nil
}

func parseNumeric(s string) (interface{}, error) {
	// Remove common currency/formatting characters
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "$", "")

	// Try integer
	if _, err := fmt.Sscanf(s, "%d"); err == nil {
		var i int
		fmt.Sscanf(s, "%d", &i)
		return i, nil
	}

	// Try float
	var f float64
	if _, err := fmt.Sscanf(s, "%f", &f); err == nil {
		return f, nil
	}

	return nil, fmt.Errorf("not numeric")
}
