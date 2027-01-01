package validation

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riyadennis/identity-server/internal/business/store"
)

func TestValidateUser(t *testing.T) {
	scenarios := []struct {
		name          string
		user          *store.User
		expectedError error
	}{
		{
			name:          "empty user",
			user:          nil,
			expectedError: errEmptyUser,
		},
		{
			name:          "missing first name",
			user:          &store.User{},
			expectedError: errMissingFirstName,
		},
		{
			name: "missing last name",
			user: &store.User{
				FirstName: "John",
			},
			expectedError: errMissingLastName,
		},
		{
			name: "missing email",
			user: &store.User{
				FirstName: "John",
				LastName:  "Doe",
			},
			expectedError: errMissingEmail,
		},
		{
			name: "invalid email",
			user: &store.User{
				FirstName: "John",
				LastName:  "Doe",
				Email:     "INVALID",
			},
			expectedError: errInvalidEmail,
		},
		{
			name: "missing terms",
			user: &store.User{
				FirstName: "John",
				LastName:  "Doe",
				Email:     "john.doe@test.com",
			},
			expectedError: errTermsMissing,
		},
		{
			name: "missing terms",
			user: &store.User{
				FirstName: "John",
				LastName:  "Doe",
				Email:     "john.doe@test.com",
				Terms:     true,
			},
			expectedError: nil,
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			err := ValidateUser(sc.user)
			if !errors.Is(err, sc.expectedError) {
				t.Fatalf("expected err %v, got %v", sc.expectedError, err)
			}
		})
	}
}

func testTokenConfig() *store.TokenConfig {
	return &store.TokenConfig{
		TokenTTL:      time.Hour,
		Issuer:        "test-issuer",
		Audience:      "pbac",
		KeyPath:       "./testdata/",
		PublicKeyName: "test_public.pem",
	}
}

// testClaims are valid claims for testTokenConfig; tests change one field at a time.
func testClaims(expiry time.Time) *store.Claims {
	return &store.Claims{
		Email: "john.doe@test.com",
		Role:  store.RoleUser,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "test-issuer",
			Subject:   "user-123",
			Audience:  jwt.ClaimStrings{"pbac"},
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ExpiresAt: jwt.NewNumericDate(expiry),
		},
	}
}

func TestValidateToken(t *testing.T) {
	inOneHour := time.Now().UTC().Add(time.Hour)
	scenarios := []struct {
		name          string
		token         string
		tokenConfig   *store.TokenConfig
		expectedError string
	}{
		{
			name:          "empty token",
			token:         "",
			tokenConfig:   &store.TokenConfig{},
			expectedError: errMissingToken.Error(),
		},
		{
			name:          "missing bearer token",
			token:         "Bearer ",
			tokenConfig:   &store.TokenConfig{},
			expectedError: errMissingBearerToken.Error(),
		},
		{
			name:          "short header without bearer schema",
			token:         "abc",
			tokenConfig:   &store.TokenConfig{},
			expectedError: errMissingBearerToken.Error(),
		},
		{
			name:          "invalid token format",
			token:         "Bearer invalid.token.format",
			tokenConfig:   testTokenConfig(),
			expectedError: "token is malformed",
		},
		{
			name:  "missing key file",
			token: generateTestToken(t, testClaims(inOneHour)),
			tokenConfig: func() *store.TokenConfig {
				tc := testTokenConfig()
				tc.PublicKeyName = "nonexistent.pem"
				return tc
			}(),
			expectedError: errTokenKeyNotFound.Error(),
		},
		{
			name:          "expired token",
			token:         generateTestToken(t, testClaims(time.Now().UTC().Add(-1*time.Hour))),
			tokenConfig:   testTokenConfig(),
			expectedError: fmt.Sprintf("%s: %s", jwt.ErrTokenInvalidClaims, jwt.ErrTokenExpired),
		},
		{
			name: "token without expiry",
			token: func() string {
				c := testClaims(inOneHour)
				c.ExpiresAt = nil
				return BearerSchema + signTestClaims(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: jwt.ErrTokenRequiredClaimMissing.Error(),
		},
		{
			name: "wrong issuer",
			token: func() string {
				c := testClaims(inOneHour)
				c.Issuer = "wrong-issuer"
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errInvalidToken.Error(),
		},
		{
			name: "wrong audience",
			token: func() string {
				c := testClaims(inOneHour)
				c.Audience = jwt.ClaimStrings{"local"}
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errInvalidAudience.Error(),
		},
		{
			name: "missing audience",
			token: func() string {
				c := testClaims(inOneHour)
				c.Audience = nil
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errInvalidAudience.Error(),
		},
		{
			name: "audience not checked when not configured",
			token: func() string {
				c := testClaims(inOneHour)
				c.Audience = jwt.ClaimStrings{"local"}
				return generateTestToken(t, c)
			}(),
			tokenConfig: func() *store.TokenConfig {
				tc := testTokenConfig()
				tc.Audience = ""
				return tc
			}(),
		},
		{
			name: "audience among several",
			token: func() string {
				c := testClaims(inOneHour)
				c.Audience = jwt.ClaimStrings{"other", "pbac"}
				return generateTestToken(t, c)
			}(),
			tokenConfig: testTokenConfig(),
		},
		{
			name: "missing subject",
			token: func() string {
				c := testClaims(inOneHour)
				c.Subject = ""
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errMissingSubject.Error(),
		},
		{
			name: "missing role (token issued before role claims)",
			token: func() string {
				c := testClaims(inOneHour)
				c.Role = ""
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errInvalidRole.Error(),
		},
		{
			name: "unknown role",
			token: func() string {
				c := testClaims(inOneHour)
				c.Role = "superuser"
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errInvalidRole.Error(),
		},
		{
			name: "upper case role is not a role claim value",
			token: func() string {
				c := testClaims(inOneHour)
				c.Role = "ADMIN"
				return generateTestToken(t, c)
			}(),
			tokenConfig:   testTokenConfig(),
			expectedError: errInvalidRole.Error(),
		},
		{
			name:        "valid user token",
			token:       generateTestToken(t, testClaims(inOneHour)),
			tokenConfig: testTokenConfig(),
		},
		{
			name: "valid admin token",
			token: func() string {
				c := testClaims(inOneHour)
				c.Role = store.RoleAdmin
				return generateTestToken(t, c)
			}(),
			tokenConfig: testTokenConfig(),
		},
		{
			name: "lower case bearer schema",
			token: func() string {
				return "bearer " + signTestClaims(t, testClaims(inOneHour))
			}(),
			tokenConfig: testTokenConfig(),
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			claims, err := ValidateToken(sc.token, sc.tokenConfig)
			if sc.expectedError == "" {
				require.NoError(t, err)
				require.NotNil(t, claims)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), sc.expectedError)
			assert.Nil(t, claims)
		})
	}
}

func TestValidateTokenClaimsRoundTrip(t *testing.T) {
	tc := testTokenConfig()
	privateKeyData, err := os.ReadFile("testdata/test_private.pem")
	require.NoError(t, err)

	now := time.Now().UTC()
	issued := store.NewClaims(tc, "user-42", "jane@test.com", "ADMIN", now)
	token, err := store.GenerateToken(logrus.New(), privateKeyData, issued)
	require.NoError(t, err)

	claims, err := ValidateToken(BearerSchema+token.AccessToken, tc)
	require.NoError(t, err)

	assert.Equal(t, "user-42", claims.Subject)
	assert.Equal(t, "jane@test.com", claims.Email)
	assert.Equal(t, store.RoleAdmin, claims.Role)
	assert.Equal(t, "test-issuer", claims.Issuer)
	assert.Equal(t, jwt.ClaimStrings{"pbac"}, claims.Audience)
	require.NotNil(t, claims.IssuedAt)
	require.NotNil(t, claims.ExpiresAt)
	assert.Equal(t, now.Unix(), claims.IssuedAt.Unix())
	assert.Equal(t, now.Add(time.Hour).Unix(), claims.ExpiresAt.Unix())
	assert.Equal(t, fmt.Sprintf("%d", claims.ExpiresAt.Unix()), token.TokenTTL)
}

// generateTestToken signs claims with the test private key and returns an Authorization header value.
func generateTestToken(t *testing.T, claims *store.Claims) string {
	t.Helper()

	privateKeyData, err := os.ReadFile("testdata/test_private.pem")
	require.NoError(t, err)

	signedToken, err := store.GenerateToken(logrus.New(), privateKeyData, claims)
	require.NoError(t, err)

	return BearerSchema + signedToken.AccessToken
}

// signTestClaims signs claims directly, so claims GenerateToken refuses (e.g. no expiry) can be tested.
func signTestClaims(t *testing.T, claims *store.Claims) string {
	t.Helper()

	privateKeyData, err := os.ReadFile("testdata/test_private.pem")
	require.NoError(t, err)
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(privateKeyData)
	require.NoError(t, err)

	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(privateKey)
	require.NoError(t, err)

	return signed
}
