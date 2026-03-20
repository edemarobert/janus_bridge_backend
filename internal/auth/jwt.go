package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims represents the JWT claims with legacy credential mapping
type Claims struct {
	UserID      string            `json:"user_id"`
	Email       string            `json:"email"`
	Permissions []string          `json:"permissions"`
	LegacyCreds map[string]string `json:"legacy_creds"` // Maps system type to legacy user ID
	jwt.RegisteredClaims
}

// TokenValidator validates JWT tokens and performs claims mapping
type TokenValidator struct {
	signingKey string
	issuer     string
}

// NewTokenValidator creates a new token validator
func NewTokenValidator(signingKey, issuer string) *TokenValidator {
	return &TokenValidator{
		signingKey: signingKey,
		issuer:     issuer,
	}
}

// ValidateToken validates and parses a JWT token
func (tv *TokenValidator) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(tv.signingKey), nil
	})

	if err != nil {
		return nil, fmt.Errorf("token parsing failed: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	// Validate issuer
	if claims.Issuer != tv.issuer {
		return nil, fmt.Errorf("invalid token issuer")
	}

	// Validate expiration
	if claims.ExpiresAt != nil && claims.ExpiresAt.Before(time.Now()) {
		return nil, fmt.Errorf("token expired")
	}

	return claims, nil
}

// MapLegacyCredentials maps modern user claims to legacy credentials
// This would typically query a credential mapping service
func (tv *TokenValidator) MapLegacyCredentials(userID string, systemType string) (string, error) {
	// TODO: Implement mapping service integration
	// For now, return a placeholder
	return fmt.Sprintf("legacy_%s_%s", userID, systemType), nil
}
