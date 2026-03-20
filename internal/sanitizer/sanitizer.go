package sanitizer

import (
	"strings"
	"time"
)

// ResponseSanitizer cleans and normalizes legacy system responses
type ResponseSanitizer struct{}

// NewResponseSanitizer creates a new response sanitizer
func NewResponseSanitizer() *ResponseSanitizer {
	return &ResponseSanitizer{}
}

// SanitizeString removes trailing spaces and normalizes strings
func (rs *ResponseSanitizer) SanitizeString(s string) string {
	return strings.TrimSpace(s)
}

// SanitizeDate converts legacy date formats to ISO-8601
func (rs *ResponseSanitizer) SanitizeDate(dateStr string, layout string) (string, error) {
	t, err := time.Parse(layout, dateStr)
	if err != nil {
		return "", err
	}
	return t.Format(time.RFC3339), nil
}

// SanitizeNumber removes non-numeric characters except decimal point
func (rs *ResponseSanitizer) SanitizeNumber(numStr string) string {
	// Keep only digits and decimal point
	var result strings.Builder
	for _, r := range numStr {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// SanitizeResponse cleans a response object recursively
func (rs *ResponseSanitizer) SanitizeResponse(data map[string]interface{}) map[string]interface{} {
	sanitized := make(map[string]interface{})

	for key, value := range data {
		sanitized[key] = rs.sanitizeValue(value)
	}

	return sanitized
}

// sanitizeValue recursively sanitizes different value types
func (rs *ResponseSanitizer) sanitizeValue(value interface{}) interface{} {
	switch v := value.(type) {
	case string:
		return rs.SanitizeString(v)
	case map[string]interface{}:
		return rs.SanitizeResponse(v)
	case []interface{}:
		sanitizedList := make([]interface{}, len(v))
		for i, item := range v {
			sanitizedList[i] = rs.sanitizeValue(item)
		}
		return sanitizedList
	default:
		return v
	}
}
