package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"
)

// MainframeAdapter handles communication with mainframe systems (COBOL, CICS)
type MainframeAdapter struct {
	host       string
	port       int
	timeout    time.Duration
	connected  bool
	conn       net.Conn
	maxRetries int
}

// COBOLRecord represents a COBOL fixed-width record
type COBOLRecord struct {
	TransactionID string // 6 chars
	RecordType    string // 2 chars
	DataArea      string // Variable length
}

// NewMainframeAdapter creates a new mainframe adapter
func NewMainframeAdapter(host string, port int, timeout time.Duration) *MainframeAdapter {
	return &MainframeAdapter{
		host:       host,
		port:       port,
		timeout:    timeout,
		maxRetries: 3,
	}
}

// Connect establishes a connection to the mainframe
func (ma *MainframeAdapter) Connect(ctx context.Context) error {
	dialer := net.Dialer{Timeout: ma.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ma.host, ma.port))
	if err != nil {
		return fmt.Errorf("failed to connect to mainframe: %w", err)
	}
	ma.conn = conn
	ma.connected = true
	return nil
}

// Disconnect closes the connection to the mainframe
func (ma *MainframeAdapter) Disconnect() error {
	if ma.conn != nil {
		ma.connected = false
		return ma.conn.Close()
	}
	return nil
}

// Execute implements LegacyExecutor for mainframe systems
func (ma *MainframeAdapter) Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResponse, error) {
	start := time.Now()

	if !ma.connected {
		if err := ma.Connect(ctx); err != nil {
			return nil, fmt.Errorf("cannot execute: not connected - %w", err)
		}
	}

	// 1. Serialize payload to COBOL fixed-width format
	cobolData, err := ma.serializeToCobol(req.Payload, req.Operation)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize to COBOL: %w", err)
	}

	// 2. Send request with retry logic
	var respData []byte
	for attempt := 0; attempt < ma.maxRetries; attempt++ {
		respData, err = ma.sendRequest(ctx, cobolData)
		if err == nil {
			break
		}
		if attempt < ma.maxRetries-1 {
			time.Sleep(time.Duration((attempt+1)*100) * time.Millisecond)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to send request after %d retries: %w", ma.maxRetries, err)
	}

	// 3. Deserialize COBOL response
	parsedResp, err := ma.deserializeCobol(respData)
	if err != nil {
		return nil, fmt.Errorf("failed to deserialize COBOL response: %w", err)
	}

	resp := &ExecutionResponse{
		Success:    true,
		Data:       parsedResp,
		ExecutedAt: time.Now(),
		Latency:    time.Since(start),
	}

	return resp, nil
}

// sendRequest sends a request to the mainframe and receives response
func (ma *MainframeAdapter) sendRequest(_ context.Context, data []byte) ([]byte, error) {
	if ma.conn == nil {
		return nil, fmt.Errorf("no active connection")
	}

	// Set write deadline
	ma.conn.SetWriteDeadline(time.Now().Add(ma.timeout))
	_, err := ma.conn.Write(data)
	if err != nil {
		ma.connected = false
		return nil, fmt.Errorf("failed to write to mainframe: %w", err)
	}

	// Set read deadline
	ma.conn.SetReadDeadline(time.Now().Add(ma.timeout))
	respBuf := make([]byte, 65536) // 64KB buffer
	n, err := ma.conn.Read(respBuf)
	if err != nil {
		ma.connected = false
		return nil, fmt.Errorf("failed to read from mainframe: %w", err)
	}

	return respBuf[:n], nil
}

// serializeToCobol converts JSON payload to fixed-width COBOL record format
func (ma *MainframeAdapter) serializeToCobol(payload map[string]interface{}, operation string) ([]byte, error) {
	// COBOL Record Format:
	// Positions 1-4:   Record length (4 bytes, big-endian)
	// Positions 5-10:  Transaction ID (6 chars, left-padded)
	// Positions 11-12: Record Type (2 chars)
	// Positions 13+:   Data Area (variable)

	// Serialize payload to JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	// Ensure operation is max 2 chars
	recType := operation
	if len(recType) > 2 {
		recType = recType[:2]
	}
	recType = strings.ToUpper(recType)

	// Build record
	header := make([]byte, 0, 12+len(jsonData))

	// Transaction ID (6 chars) - generate unique ID based on timestamp
	txnID := fmt.Sprintf("%06d", time.Now().Nanosecond()%1000000)
	header = append(header, []byte(txnID)...)

	// Record type (2 chars)
	header = append(header, []byte(fmt.Sprintf("%-2s", recType))...)

	// Length of data area (4 bytes, big-endian)
	dataLen := len(jsonData)
	header = append(header, byte((dataLen>>24)&0xFF))
	header = append(header, byte((dataLen>>16)&0xFF))
	header = append(header, byte((dataLen>>8)&0xFF))
	header = append(header, byte(dataLen&0xFF))

	// Append data
	record := append(header, jsonData...)

	return record, nil
}

// deserializeCobol converts fixed-width COBOL response to JSON
func (ma *MainframeAdapter) deserializeCobol(data []byte) (map[string]interface{}, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("response too short: expected at least 12 bytes, got %d", len(data))
	}

	// Parse header
	txnID := strings.TrimSpace(string(data[0:6]))
	recType := strings.TrimSpace(string(data[6:8]))

	// Parse data length
	dataLen := int(data[8])<<24 | int(data[9])<<16 | int(data[10])<<8 | int(data[11])

	if len(data) < 12+dataLen {
		return nil, fmt.Errorf("incomplete data: expected %d bytes, got %d", 12+dataLen, len(data))
	}

	// Extract and parse data area
	dataArea := data[12 : 12+dataLen]
	var result map[string]interface{}

	// Try to unmarshal as JSON
	err := json.Unmarshal(dataArea, &result)
	if err != nil {
		// If not JSON, treat as raw text response
		result = map[string]interface{}{
			"raw_response": string(dataArea),
		}
	}

	// Add metadata
	result["_txn_id"] = txnID
	result["_record_type"] = recType

	return result, nil
}

// HealthCheck verifies connectivity to the mainframe
func (ma *MainframeAdapter) HealthCheck(ctx context.Context) error {
	// Create a new connection for health check
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ma.host, ma.port))
	if err != nil {
		ma.connected = false
		return fmt.Errorf("health check failed: cannot connect to mainframe at %s:%d - %w", ma.host, ma.port, err)
	}
	defer conn.Close()

	// Send a simple echo/health check request
	// Transaction ID: HEALTH, Record Type: HC, Data: empty
	healthReq := []byte("HEALTH")
	healthReq = append(healthReq, []byte("HC")...)
	healthReq = append(healthReq, 0, 0, 0, 0) // 0-length data

	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err = conn.Write(healthReq)
	if err != nil {
		return fmt.Errorf("health check failed: unable to write to mainframe - %w", err)
	}

	// Read response
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	respBuf := make([]byte, 512)
	_, err = conn.Read(respBuf)
	if err != nil {
		return fmt.Errorf("health check failed: no response from mainframe - %w", err)
	}

	// If we got here, mainframe is reachable
	ma.connected = true
	return nil
}

// Supports returns whether this adapter handles mainframe systems
func (ma *MainframeAdapter) Supports(systemType string) bool {
	return systemType == "mainframe" || systemType == "cobol" || systemType == "cics"
}
