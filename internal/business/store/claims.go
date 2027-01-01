package store

import (
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// RoleAdmin is the role claim value for administrators.
	RoleAdmin = "admin"

	// RoleUser is the role claim value for every other user.
	RoleUser = "user"

	// DefaultAudience is used when AUDIENCE is not set.
	DefaultAudience = "pbac"

	// DefaultTokenTTL is used when TOKEN_TTL is not set or is invalid.
	DefaultTokenTTL = time.Hour
)

// Claims are the claims carried by every access token issued by identity-server.
type Claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	jwt.RegisteredClaims
}

// NewClaims builds the claims for a user's access token, issued at now.
func NewClaims(tc *TokenConfig, userID, email, role string, now time.Time) *Claims {
	c := &Claims{
		Email: email,
		Role:  NormaliseRole(role),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tc.Issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tc.TTL())),
		},
	}
	if tc.Audience != "" {
		c.Audience = jwt.ClaimStrings{tc.Audience}
	}

	return c
}

// NormaliseRole maps a stored role to a role claim value.
// The database default is "user", while the GraphQL API stores the enum values "ADMIN"/"USER",
// so the comparison is case-insensitive. Anything that is not admin is treated as user.
func NormaliseRole(role string) string {
	if strings.EqualFold(strings.TrimSpace(role), RoleAdmin) {
		return RoleAdmin
	}

	return RoleUser
}

// IsValidRole reports whether role is a role claim value that identity-server issues.
func IsValidRole(role string) bool {
	return role == RoleAdmin || role == RoleUser
}

// TTL returns the configured token lifetime, or DefaultTokenTTL when unset.
func (tc *TokenConfig) TTL() time.Duration {
	if tc.TokenTTL <= 0 {
		return DefaultTokenTTL
	}

	return tc.TokenTTL
}

// PrivateKeyPath is the path of the RSA private key used to sign tokens.
// KEY_PATH is used as a prefix, so it needs a trailing slash (e.g. /var/keys/).
func (tc *TokenConfig) PrivateKeyPath() string {
	return tc.KeyPath + tc.PrivateKeyName
}

// PublicKeyPath is the path of the RSA public key used to verify tokens.
func (tc *TokenConfig) PublicKeyPath() string {
	return tc.KeyPath + tc.PublicKeyName
}
