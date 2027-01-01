package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testKeyPath = "../../business/validation/testdata/"

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func newAuthConfig() *AuthConfig {
	return &AuthConfig{
		TokenConfig: &store.TokenConfig{
			KeyPath:        testKeyPath,
			PrivateKeyName: "test_private.pem",
			PublicKeyName:  "test_public.pem",
			Issuer:         "test",
			Audience:       "pbac",
		},
		Logger: logrus.New(),
	}
}

func validToken(t *testing.T) string {
	t.Helper()
	return tokenWithRole(t, store.RoleUser)
}

func tokenWithRole(t *testing.T, role string) string {
	t.Helper()
	pemBytes, err := os.ReadFile(testKeyPath + "test_private.pem")
	require.NoError(t, err)
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(pemBytes)
	require.NoError(t, err)

	claims := &store.Claims{
		Email: "user@test.com",
		Role:  role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "test",
			Subject:   "user-123",
			Audience:  jwt.ClaimStrings{"pbac"},
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(privateKey)
	require.NoError(t, err)
	return tok
}

func TestAuth_MissingToken(t *testing.T) {
	ac := newAuthConfig()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	ac.Auth(okHandler()).ServeHTTP(rr, req)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestAuth_InvalidToken(t *testing.T) {
	ac := newAuthConfig()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer not-a-real-token")
	rr := httptest.NewRecorder()
	ac.Auth(okHandler()).ServeHTTP(rr, req)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestAuth_ValidToken(t *testing.T) {
	ac := newAuthConfig()
	tok := "Bearer " + validToken(t)
	reached := false
	handler := ac.Auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		claims, ok := ClaimsFromContext(r.Context())
		assert.True(t, ok)
		assert.Equal(t, "user-123", claims.Subject)
		assert.Equal(t, "user@test.com", claims.Email)
		assert.Equal(t, store.RoleUser, claims.Role)
		assert.Equal(t, tok, r.Context().Value(AccessTokenKey))
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", tok)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.True(t, reached)
}

func TestAuth_WrongAudience(t *testing.T) {
	ac := newAuthConfig()
	ac.TokenConfig.Audience = "someone-else"
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+validToken(t))
	rr := httptest.NewRecorder()
	ac.Auth(okHandler()).ServeHTTP(rr, req)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestClaimsFromContext_Missing(t *testing.T) {
	claims, ok := ClaimsFromContext(context.Background())
	assert.False(t, ok)
	assert.Nil(t, claims)
}

func TestRequireRole(t *testing.T) {
	scenarios := []struct {
		name         string
		token        string
		expectedCode int
	}{
		{name: "no token", token: "", expectedCode: http.StatusUnauthorized},
		{name: "user is forbidden", token: "Bearer " + tokenWithRole(t, store.RoleUser), expectedCode: http.StatusForbidden},
		{name: "admin is allowed", token: "Bearer " + tokenWithRole(t, store.RoleAdmin), expectedCode: http.StatusOK},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			ac := newAuthConfig()
			handler := ac.Auth(RequireRole(store.RoleAdmin)(okHandler()))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if sc.token != "" {
				req.Header.Set("Authorization", sc.token)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			assert.Equal(t, sc.expectedCode, rr.Code)
		})
	}

	t.Run("without Auth", func(t *testing.T) {
		rr := httptest.NewRecorder()
		RequireRole(store.RoleAdmin)(okHandler()).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusUnauthorized, rr.Code)
	})
}
