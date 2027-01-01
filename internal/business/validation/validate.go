package validation

import (
	"errors"
	"os"
	"regexp"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/riyadennis/identity-server/internal/business/store"
)

var (
	errEmptyUser        = errors.New("empty user details")
	errMissingFirstName = errors.New("missing first name")
	errMissingLastName  = errors.New("missing last name")
	errMissingEmail     = errors.New("missing email")
	errInvalidEmail     = errors.New("invalid email")
	errTermsMissing     = errors.New("please select terms")

	errMissingToken       = errors.New("missing token in header")
	errMissingBearerToken = errors.New("missing bearer token in header")
	errInvalidToken       = errors.New("invalid token")
	errTokenKeyNotFound   = errors.New("key to validate token not found")
	errInvalidTokenMethod = errors.New("invalid token method")
	errInvalidAudience    = errors.New("invalid token audience")
	errMissingSubject     = errors.New("token has no subject")
	errInvalidRole        = errors.New("invalid role in token")
)

const (
	// BearerSchema is expected prefix for token from authorisation header.
	BearerSchema = "Bearer "
)

// ValidateUser checks registration request validity.
func ValidateUser(u *store.User) error {
	if u == nil {
		return errEmptyUser
	}
	if u.FirstName == "" {
		return errMissingFirstName
	}
	if u.LastName == "" {
		return errMissingLastName
	}
	if u.Email == "" {
		return errMissingEmail
	}

	if err := ValidateEmail(u.Email); err != nil {
		return err
	}
	if !u.Terms {
		return errTermsMissing
	}

	return nil
}

func ValidateEmail(email string) error {
	re := regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,4}$`)
	if !re.MatchString(email) {
		return errInvalidEmail
	}

	return nil
}

// ValidateToken checks an "Authorization: Bearer <jwt>" header value and returns the token's claims.
// It verifies the RS256 signature, expiry, issuer, audience (when configured), subject and role.
func ValidateToken(token string, tc *store.TokenConfig) (*store.Claims, error) {
	if token == "" {
		return nil, errMissingToken
	}

	if len(token) < len(BearerSchema) || !strings.EqualFold(token[:len(BearerSchema)], BearerSchema) {
		return nil, errMissingBearerToken
	}

	raw := strings.TrimSpace(token[len(BearerSchema):])
	if raw == "" {
		return nil, errMissingBearerToken
	}

	if tc == nil {
		return nil, errTokenKeyNotFound
	}

	claims := &store.Claims{}
	t, err := jwt.ParseWithClaims(
		raw, claims, fetchKey(tc.PublicKeyPath()),
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}
	if !t.Valid {
		return nil, errInvalidToken
	}
	if claims.Issuer != tc.Issuer {
		return nil, errInvalidToken
	}
	if tc.Audience != "" && !hasAudience(claims.Audience, tc.Audience) {
		return nil, errInvalidAudience
	}
	if claims.Subject == "" {
		return nil, errMissingSubject
	}
	if !store.IsValidRole(claims.Role) {
		return nil, errInvalidRole
	}

	return claims, nil
}

func hasAudience(audiences jwt.ClaimStrings, expected string) bool {
	for _, aud := range audiences {
		if aud == expected {
			return true
		}
	}

	return false
}

func fetchKey(keyPath string) jwt.Keyfunc {
	return func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, errInvalidTokenMethod
		}

		key, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, errTokenKeyNotFound
		}

		publicKey, e := jwt.ParseRSAPublicKeyFromPEM(key)
		if e != nil {
			return nil, e
		}

		return publicKey, nil
	}
}
