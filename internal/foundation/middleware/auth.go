package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/business/validation"
	"github.com/riyadennis/identity-server/internal/foundation"
	"github.com/sirupsen/logrus"
)

type contextKey string

const (
	// UserClaimsKey holds the validated *store.Claims of the caller.
	UserClaimsKey contextKey = "claims"

	// AccessTokenKey holds the raw Authorization header value.
	AccessTokenKey contextKey = "accessToken"
)

type AuthConfig struct {
	TokenConfig *store.TokenConfig
	Logger      *logrus.Logger
}

// Auth is the middleware that should be used for endpoints that needs jwt Token authentication.
// If Token is not present or is invalid, then the user is denied access to the wrapped endpoint.
func (ac *AuthConfig) Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headerToken := r.Header.Get("Authorization")
		claims, err := validation.ValidateToken(headerToken, ac.TokenConfig)
		if err != nil {
			ac.Logger.Errorf("invalid token: %v", err)
			foundation.ErrorResponse(w, http.StatusUnauthorized, err, foundation.UnAuthorised)
			return
		}

		ctx := context.WithValue(r.Context(), UserClaimsKey, claims)
		ctx = context.WithValue(ctx, AccessTokenKey, headerToken)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ClaimsFromContext returns the claims stored by Auth, if any.
func ClaimsFromContext(ctx context.Context) (*store.Claims, bool) {
	claims, ok := ctx.Value(UserClaimsKey).(*store.Claims)
	if !ok || claims == nil {
		return nil, false
	}

	return claims, true
}

var (
	errForbidden     = errors.New("forbidden: insufficient role")
	errMissingClaims = errors.New("missing token claims")
)

// RequireRole only lets requests through whose token role claim is role.
// It must run after Auth.
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				foundation.ErrorResponse(w, http.StatusUnauthorized, errMissingClaims, foundation.UnAuthorised)
				return
			}
			if claims.Role != role {
				foundation.ErrorResponse(w, http.StatusForbidden, errForbidden, foundation.UnAuthorised)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
