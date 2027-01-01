package rest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
	"github.com/riyadennis/identity-server/internal/foundation/middleware"
)

const testKeyPath = "../../internal/business/validation/testdata/"

func testTokenConfig() *store.TokenConfig {
	return &store.TokenConfig{
		Issuer:         "TEST",
		Audience:       "pbac",
		KeyPath:        testKeyPath,
		PrivateKeyName: "test_private.pem",
		PublicKeyName:  "test_public.pem",
		TokenTTL:       time.Hour,
	}
}

func bearerToken(t *testing.T, tc *store.TokenConfig, userID, email, role string) string {
	t.Helper()
	key, err := os.ReadFile(tc.PrivateKeyPath())
	require.NoError(t, err)
	token, err := store.GenerateToken(logrus.New(), key, store.NewClaims(tc, userID, email, role, time.Now().UTC()))
	require.NoError(t, err)
	return "Bearer " + token.AccessToken
}

func TestMe(t *testing.T) {
	claims := &store.Claims{
		Email:            "jane@test.com",
		Role:             store.RoleUser,
		RegisteredClaims: jwt.RegisteredClaims{Subject: "user-1"},
	}

	scenarios := []struct {
		name         string
		claims       *store.Claims
		store        *mocks.Store
		expectedCode int
		expectedErr  string
		expected     *MeResponse
	}{
		{
			name:         "no claims in context",
			store:        &mocks.Store{},
			expectedCode: http.StatusUnauthorized,
			expectedErr:  foundation.UnAuthorised,
		},
		{
			name:         "store error",
			claims:       claims,
			store:        &mocks.Store{Error: errors.New("db down")},
			expectedCode: http.StatusInternalServerError,
			expectedErr:  foundation.DatabaseError,
		},
		{
			name:         "user not found",
			claims:       claims,
			store:        &mocks.Store{},
			expectedCode: http.StatusNotFound,
			expectedErr:  foundation.UserDoNotExist,
		},
		{
			name:   "found",
			claims: claims,
			store: &mocks.Store{User: &store.User{
				ID: "user-1", Email: "jane@test.com", FirstName: "Jane", LastName: "Doe",
				Password: "hash", Role: "ADMIN",
			}},
			expectedCode: http.StatusOK,
			expected: &MeResponse{
				ID: "user-1", Email: "jane@test.com", FirstName: "Jane", LastName: "Doe", Role: store.RoleAdmin,
			},
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			h := NewHandler(sc.store, &mocks.Authenticator{}, testTokenConfig(), logrus.New())
			r := httptest.NewRequest(http.MethodGet, "/user"+MeEndPoint, nil)
			if sc.claims != nil {
				r = r.WithContext(context.WithValue(r.Context(), middleware.UserClaimsKey, sc.claims))
			}
			w := httptest.NewRecorder()

			h.Me(w, r)

			assert.Equal(t, sc.expectedCode, w.Code)
			if sc.expected != nil {
				body := map[string]interface{}{}
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
				assert.Equal(t, map[string]interface{}{
					"id":         sc.expected.ID,
					"email":      sc.expected.Email,
					"first_name": sc.expected.FirstName,
					"last_name":  sc.expected.LastName,
					"role":       sc.expected.Role,
				}, body, "only these fields, and never the password")
				return
			}
			resp := response(t, w.Body)
			assert.Equal(t, sc.expectedCode, resp.Status)
			assert.Equal(t, sc.expectedErr, resp.ErrorCode)
		})
	}
}

func TestMeRoute(t *testing.T) {
	tc := testTokenConfig()
	st := &mocks.Store{User: &store.User{
		ID: "user-1", Email: "jane@test.com", FirstName: "Jane", LastName: "Doe", Role: "user",
	}}
	router := LoadRESTEndpoints(tc, logrus.New(), st, &mocks.Authenticator{})

	t.Run("no token", func(t *testing.T) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/user/me", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("valid token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/user/me", nil)
		req.Header.Set("Authorization", bearerToken(t, tc, "user-1", "jane@test.com", store.RoleUser))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		resp := &MeResponse{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), resp))
		assert.Equal(t, MeResponse{
			ID: "user-1", Email: "jane@test.com", FirstName: "Jane", LastName: "Doe", Role: store.RoleUser,
		}, *resp)
	})

	t.Run("token for another audience", func(t *testing.T) {
		other := testTokenConfig()
		other.Audience = "local"
		req := httptest.NewRequest(http.MethodGet, "/user/me", nil)
		req.Header.Set("Authorization", bearerToken(t, other, "user-1", "jane@test.com", store.RoleUser))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestAdminRoutesRequireAdminRole(t *testing.T) {
	tc := testTokenConfig()
	router := LoadRESTEndpoints(tc, logrus.New(), &mocks.Store{}, &mocks.Authenticator{})

	req := httptest.NewRequest(http.MethodDelete, "/admin/delete/123", nil)
	req.Header.Set("Authorization", bearerToken(t, tc, "user-1", "jane@test.com", store.RoleUser))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestLoginIssuesClaims(t *testing.T) {
	tc := testTokenConfig()
	h := NewHandler(&mocks.Store{User: &store.User{
		ID: "user-1", Email: "jane@test.com", Role: "ADMIN",
	}}, &mocks.Authenticator{ReturnVal: true}, tc, logrus.New())

	rr := httptest.NewRecorder()
	h.Login(rr, loginRequest(t, "jane@test.com", "pass"))
	require.Equal(t, http.StatusOK, rr.Code)

	body := map[string]interface{}{}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, float64(http.StatusOK), body["status"])
	assert.Equal(t, "Bearer", body["token_type"])
	assert.Equal(t, "", body["last_refresh"])
	assert.NotEmpty(t, body["expiry"])
	assert.NotEmpty(t, body["token_ttl"])
	accessToken, ok := body["access_token"].(string)
	require.True(t, ok)

	parsed := &store.Claims{}
	_, _, err := jwt.NewParser().ParseUnverified(accessToken, parsed)
	require.NoError(t, err)
	assert.Equal(t, "user-1", parsed.Subject)
	assert.Equal(t, "jane@test.com", parsed.Email)
	assert.Equal(t, store.RoleAdmin, parsed.Role)
	assert.Equal(t, "TEST", parsed.Issuer)
	assert.Equal(t, jwt.ClaimStrings{"pbac"}, parsed.Audience)
	require.NotNil(t, parsed.IssuedAt)
}
