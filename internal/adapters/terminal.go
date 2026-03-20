package adapters

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"
)

// TerminalAdapter handles communication with legacy terminal applications (TSO, Windows 2003, Telnet/SSH)
type TerminalAdapter struct {
	host       string
	port       int
	timeout    time.Duration
	connected  bool
	conn       net.Conn
	reader     *bufio.Reader
	username   string
	password   string
	maxRetries int
}

// TerminalCommand represents a terminal command to execute
type TerminalCommand struct {
	Command   string
	WaitFor   string        // Text to wait for in output before returning
	Timeout   time.Duration // How long to wait for response
	ParseType string        // "json", "csv", "table", "raw"
}

// NewTerminalAdapter creates a new terminal adapter
func NewTerminalAdapter(host string, port int, timeout time.Duration) *TerminalAdapter {
	return &TerminalAdapter{
		host:       host,
		port:       port,
		timeout:    timeout,
		maxRetries: 3,
	}
}

// SetCredentials sets username and password for terminal login
func (ta *TerminalAdapter) SetCredentials(username, password string) {
	ta.username = username
	ta.password = password
}

// Connect establishes a connection to the terminal system
func (ta *TerminalAdapter) Connect(ctx context.Context) error {
	ctx2, cancel := context.WithTimeout(ctx, ta.timeout)
	defer cancel()

	var d net.Dialer
	addr := fmt.Sprintf("%s:%d", ta.host, ta.port)

	conn, err := d.DialContext(ctx2, "tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to connect to terminal %s: %w", addr, err)
	}

	ta.conn = conn
	ta.reader = bufio.NewReader(conn)
	ta.connected = true

	// Read initial prompt/banner
	ta.readUntilPrompt(ctx, 2*time.Second)

	return nil
}

// Disconnect closes the terminal connection
func (ta *TerminalAdapter) Disconnect() error {
	if ta.conn != nil {
		ta.connected = false
		return ta.conn.Close()
	}
	return nil
}

// Execute implements LegacyExecutor for terminal-based systems
func (ta *TerminalAdapter) Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResponse, error) {
	start := time.Now()

	if !ta.connected {
		if err := ta.Connect(ctx); err != nil {
			return nil, fmt.Errorf("cannot execute: not connected - %w", err)
		}
	}

	// 1. Extract command and parsing info from payload
	command, parseType, waitFor, err := ta.parsePayload(req.Payload)
	if err != nil {
		return nil, fmt.Errorf("failed to parse command payload: %w", err)
	}

	// 2. Send command and get response with retry logic
	var output string
	for attempt := 0; attempt < ta.maxRetries; attempt++ {
		output, err = ta.sendCommand(ctx, command, waitFor)
		if err == nil {
			break
		}
		if attempt < ta.maxRetries-1 {
			time.Sleep(time.Duration((attempt+1)*100) * time.Millisecond)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to execute command after %d retries: %w", ta.maxRetries, err)
	}

	// 3. Parse terminal output based on type
	data, err := ta.parseOutput(output, parseType)
	if err != nil {
		return nil, fmt.Errorf("failed to parse terminal output: %w", err)
	}

	resp := &ExecutionResponse{
		Success:    true,
		Data:       data,
		ExecutedAt: time.Now(),
		Latency:    time.Since(start),
	}

	return resp, nil
}

// parsePayload extracts command, parsing type, and wait string from JSON payload
func (ta *TerminalAdapter) parsePayload(payload map[string]interface{}) (string, string, string, error) {
	// Extract command (required)
	cmd, ok := payload["command"].(string)
	if !ok || cmd == "" {
		return "", "", "", fmt.Errorf("command field is required")
	}

	// Extract parsing type (optional, defaults to "raw")
	parseType := "raw"
	if pt, ok := payload["parse_type"].(string); ok {
		parseType = pt
	}

	// Extract wait condition (optional, defaults to prompt)
	waitFor := ">"
	if wf, ok := payload["wait_for"].(string); ok && wf != "" {
		waitFor = wf
	}

	return cmd, parseType, waitFor, nil
}

// sendCommand sends a command to the terminal and reads response
func (ta *TerminalAdapter) sendCommand(ctx context.Context, command, waitFor string) (string, error) {
	// Add newline to command if not present
	if !strings.HasSuffix(command, "\n") {
		command += "\n"
	}

	// Send command
	_, err := ta.conn.Write([]byte(command))
	if err != nil {
		return "", fmt.Errorf("failed to write command: %w", err)
	}

	// Read response until wait condition
	output, err := ta.readUntilPattern(ctx, waitFor, ta.timeout)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	return output, nil
}

// readUntilPattern reads from the connection until a pattern is found
func (ta *TerminalAdapter) readUntilPattern(ctx context.Context, pattern string, timeout time.Duration) (string, error) {
	var output strings.Builder
	deadline := time.Now().Add(timeout)

	for {
		// Check context and deadline
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		if time.Now().After(deadline) {
			return output.String(), fmt.Errorf("timeout waiting for pattern: %s", pattern)
		}

		remainingTime := time.Until(deadline)
		ta.conn.SetReadDeadline(time.Now().Add(remainingTime))

		line, err := ta.reader.ReadString('\n')
		output.WriteString(line)

		if err != nil && err.Error() != "EOF" {
			return output.String(), nil // Return what we have
		}

		// Check if pattern found in output
		if strings.Contains(output.String(), pattern) {
			return output.String(), nil
		}
	}
}

// readUntilPrompt reads until typical terminal prompts appear
func (ta *TerminalAdapter) readUntilPrompt(ctx context.Context, timeout time.Duration) (string, error) {
	prompts := []string{">", "$", "#", "?", "TSO READY", "READY"}
	var output strings.Builder
	deadline := time.Now().Add(timeout)

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		if time.Now().After(deadline) {
			return output.String(), nil
		}

		remainingTime := time.Until(deadline)
		ta.conn.SetReadDeadline(time.Now().Add(remainingTime))

		line, err := ta.reader.ReadString('\n')
		output.WriteString(line)

		if err != nil {
			return output.String(), nil
		}

		// Check for any prompt
		for _, prompt := range prompts {
			if strings.Contains(output.String(), prompt) {
				return output.String(), nil
			}
		}
	}
}

// parseOutput converts terminal output to JSON based on parse type
func (ta *TerminalAdapter) parseOutput(output, parseType string) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	switch parseType {
	case "json":
		// Try to extract JSON from output
		result["raw_output"] = output
		result["parse_type"] = "json"

	case "csv":
		// Parse CSV-formatted output
		lines := strings.Split(output, "\n")
		var records []map[string]interface{}

		if len(lines) > 1 {
			headers := ta.parseCSVLine(lines[0])
			for _, line := range lines[1:] {
				if strings.TrimSpace(line) == "" {
					continue
				}
				values := ta.parseCSVLine(line)
				record := make(map[string]interface{})
				for i, header := range headers {
					if i < len(values) {
						record[header] = values[i]
					}
				}
				records = append(records, record)
			}
		}

		result["records"] = records
		result["record_count"] = len(records)
		result["parse_type"] = "csv"

	case "table":
		// Parse fixed-width table output
		lines := strings.Split(output, "\n")
		records := ta.parseTableOutput(lines)
		result["records"] = records
		result["record_count"] = len(records)
		result["parse_type"] = "table"

	case "raw":
		fallthrough
	default:
		// Return raw output as-is
		result["output"] = output
		result["lines"] = strings.Split(output, "\n")
		result["line_count"] = len(strings.Split(output, "\n"))
		result["parse_type"] = "raw"
	}

	return result, nil
}

// parseCSVLine parses a CSV line into fields
func (ta *TerminalAdapter) parseCSVLine(line string) []string {
	var fields []string
	var current strings.Builder
	inQuotes := false

	for i, r := range line {
		if r == '"' {
			inQuotes = !inQuotes
		} else if r == ',' && !inQuotes {
			fields = append(fields, strings.TrimSpace(current.String()))
			current.Reset()
		} else if i == len(line)-1 {
			current.WriteRune(r)
			fields = append(fields, strings.TrimSpace(current.String()))
		} else {
			current.WriteRune(r)
		}
	}

	return fields
}

// parseTableOutput parses fixed-width table output from legacy systems
func (ta *TerminalAdapter) parseTableOutput(lines []string) []map[string]interface{} {
	var records []map[string]interface{}

	if len(lines) < 2 {
		return records
	}

	// Detect column positions from first line (header)
	headerLine := lines[0]
	columnPositions := ta.detectColumnPositions(headerLine)

	// Parse header names
	var headers []string
	for _, pos := range columnPositions {
		header := strings.TrimSpace(pos.extract(headerLine))
		if header != "" {
			headers = append(headers, header)
		}
	}

	// Parse data rows
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}

		// Skip separator lines (dashes)
		if regexp.MustCompile(`^[\s\-]+$`).MatchString(line) {
			continue
		}

		record := make(map[string]interface{})
		for i, pos := range columnPositions {
			if i < len(headers) {
				value := strings.TrimSpace(pos.extract(line))
				record[headers[i]] = value
			}
		}
		records = append(records, record)
	}

	return records
}

// columnPosition represents a column's start and end position
type columnPosition struct {
	start int
	end   int
}

// extract extracts text from a line based on column position
func (cp columnPosition) extract(line string) string {
	if cp.start >= len(line) {
		return ""
	}
	if cp.end > len(line) {
		return line[cp.start:]
	}
	return line[cp.start:cp.end]
}

// detectColumnPositions detects column positions from header line
func (ta *TerminalAdapter) detectColumnPositions(header string) []columnPosition {
	var positions []columnPosition
	inHeader := false
	start := 0

	for i, r := range header {
		if r != ' ' && !inHeader {
			// Start of header
			start = i
			inHeader = true
		} else if r == ' ' && inHeader {
			// Check if this is end of header (followed by multiple spaces)
			if i+1 < len(header) && header[i+1] == ' ' {
				positions = append(positions, columnPosition{start, i})
				inHeader = false
			}
		}
	}

	// Add last column
	if inHeader {
		positions = append(positions, columnPosition{start, len(header)})
	}

	return positions
}

// HealthCheck verifies connectivity to the terminal
func (ta *TerminalAdapter) HealthCheck(ctx context.Context) error {
	if !ta.connected {
		if err := ta.Connect(ctx); err != nil {
			return fmt.Errorf("health check failed: cannot connect - %w", err)
		}
	}

	// Send a simple echo command to verify connectivity
	ctx2, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	output, err := ta.sendCommand(ctx2, "ECHO HEALTH CHECK", ">")
	if err != nil {
		ta.connected = false
		return fmt.Errorf("health check failed: command execution returned error - %w", err)
	}

	if strings.Contains(output, "HEALTH CHECK") || strings.Contains(output, ">") {
		ta.connected = true
		return nil
	}

	ta.connected = false
	return fmt.Errorf("health check failed: unexpected response from terminal")
}

// Supports returns whether this adapter handles terminal systems
func (ta *TerminalAdapter) Supports(systemType string) bool {
	return systemType == "terminal" || systemType == "legacy_app" || systemType == "tso" || systemType == "windows_2003"
}
