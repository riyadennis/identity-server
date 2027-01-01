package business

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/business/validation"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserCredentialsInDB(t *testing.T) {
	testCases := []struct {
		name          string
		email         string
		password      string
		mockStore     store.Store
		mockAuth      store.Authenticator
		expectedUser  *store.User
		expectedError error
	}{
		{
			name:          "user not found - read returns error",
			email:         "test@example.com",
			password:      "password123",
			mockStore:     &mocks.Store{Error: errors.New("error")},
			expectedError: errEmailNotFound,
		},
		{
			name:          "user not found - read returns nil",
			email:         "notfound@example.com",
			password:      "password123",
			mockStore:     &mocks.Store{},
			mockAuth:      &mocks.Authenticator{},
			expectedError: errEmailNotFound,
		},
		{
			name:     "authentication fails with error",
			email:    "test@example.com",
			password: "wrongpassword",
			mockStore: &mocks.Store{
				User: &store.User{
					ID:        "user123",
					Email:     "test@example.com",
					FirstName: "John",
					LastName:  "Doe",
				},
			},
			mockAuth:      &mocks.Authenticator{Error: errors.New("err")},
			expectedUser:  nil,
			expectedError: errInvalidPassword,
		},
		{
			name:     "authentication returns false",
			email:    "test@example.com",
			password: "wrongpassword",
			mockStore: &mocks.Store{
				User: &store.User{
					ID:        "user123",
					Email:     "test@example.com",
					FirstName: "John",
					LastName:  "Doe",
				},
			},
			mockAuth:      &mocks.Authenticator{ReturnVal: false},
			expectedError: errInvalidPassword,
		},
		{
			name:     "successful authentication",
			email:    "test@example.com",
			password: "correctpassword",
			mockStore: &mocks.Store{
				User: &store.User{
					ID:        "user123",
					Email:     "test@example.com",
					FirstName: "John",
					LastName:  "Doe",
				},
			},
			mockAuth: &mocks.Authenticator{ReturnVal: true},
			expectedUser: &store.User{
				ID:        "user123",
				Email:     "test@example.com",
				FirstName: "John",
				LastName:  "Doe",
			},
			expectedError: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logger := logrus.New()
			logger.SetOutput(os.Stderr)

			helper := NewHelper(tc.mockStore, tc.mockAuth, logger)
			user, err := helper.UserCredentialsInDB(context.Background(), tc.email, tc.password)

			assert.Equal(t, tc.expectedError, err)
			assert.Equal(t, tc.expectedUser, user)
		})
	}
}

const testKeyPath = "validation/testdata/"

func testTokenConfig() *store.TokenConfig {
	return &store.TokenConfig{
		Issuer:         "test-issuer",
		Audience:       "pbac",
		KeyPath:        testKeyPath,
		PrivateKeyName: "test_private.pem",
		PublicKeyName:  "test_public.pem",
		TokenTTL:       time.Hour,
	}
}

// signedToken issues a token with the test keys, as a previous login would have stored it.
func signedToken(t *testing.T, tc *store.TokenConfig, claims *store.Claims) string {
	t.Helper()
	key, err := os.ReadFile(tc.PrivateKeyPath())
	require.NoError(t, err)
	token, err := store.GenerateToken(logrus.New(), key, claims)
	require.NoError(t, err)
	return token.AccessToken
}

func TestLogin(t *testing.T) {
	futureExpiry := time.Now().Add(2 * time.Hour)
	testCases := []struct {
		name          string
		email         string
		password      string
		mockStore     store.Store
		mockAuth      store.Authenticator
		expectedError bool
	}{
		{
			name:          "invalid email format",
			email:         "not-an-email",
			password:      "password123",
			mockStore:     &mocks.Store{},
			mockAuth:      &mocks.Authenticator{},
			expectedError: true,
		},
		{
			name:          "store read fails",
			email:         "test@example.com",
			password:      "password123",
			mockStore:     &mocks.Store{Error: errors.New("db error")},
			mockAuth:      &mocks.Authenticator{},
			expectedError: true,
		},
		{
			name:     "successful login with existing token",
			email:    "test@example.com",
			password: "correctpassword",
			mockStore: &mocks.Store{
				User: &store.User{
					ID:    "user123",
					Email: "test@example.com",
				},
			},
			mockAuth: &mocks.Authenticator{
				ReturnVal: true,
				Token: &store.TokenRecord{
					ID:     "token123",
					Token:  "existing-jwt-token",
					Expiry: futureExpiry,
					TTL:    "3600",
				},
			},
			expectedError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logger := logrus.New()
			logger.SetOutput(os.Stderr)

			helper := NewHelper(tc.mockStore, tc.mockAuth, logger)
			token, err := helper.Login(context.Background(), testTokenConfig(), tc.email, tc.password)
			if tc.expectedError {
				assert.Error(t, err)
				assert.Nil(t, token)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, token)
			}
		})
	}
}

func TestManageToken(t *testing.T) {
	futureExpiry := time.Now().Add(30 * time.Minute)
	tc := testTokenConfig()
	user := &store.User{
		ID:        "user123",
		Email:     "test@example.com",
		FirstName: "John",
		LastName:  "Doe",
		Role:      "user",
	}
	now := time.Now().UTC()
	currentToken := signedToken(t, tc, store.NewClaims(tc, "user123", "test@example.com", store.RoleUser, now))

	testCases := []struct {
		name          string
		config        *store.TokenConfig
		mockStore     *mocks.Store
		mockAuth      *mocks.Authenticator
		expectedError string
		expectReuse   bool
		expectedRole  string
	}{
		{
			name:          "missing config",
			config:        nil,
			mockStore:     &mocks.Store{User: user},
			mockAuth:      &mocks.Authenticator{},
			expectedError: errMissingTokenConfig.Error(),
		},
		{
			name:          "user lookup fails",
			config:        tc,
			mockStore:     &mocks.Store{Error: errors.New("database error")},
			mockAuth:      &mocks.Authenticator{},
			expectedError: "database error",
		},
		{
			name:          "user not found",
			config:        tc,
			mockStore:     &mocks.Store{},
			mockAuth:      &mocks.Authenticator{},
			expectedError: errUserNotFound.Error(),
		},
		{
			name:         "no stored token - generate new token",
			config:       tc,
			mockStore:    &mocks.Store{User: user},
			mockAuth:     &mocks.Authenticator{},
			expectedRole: store.RoleUser,
		},
		{
			name:      "valid stored token with current claims is reused",
			config:    tc,
			mockStore: &mocks.Store{User: user},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID:     "token123",
				Token:  currentToken,
				Expiry: futureExpiry,
			}},
			expectReuse:  true,
			expectedRole: store.RoleUser,
		},
		{
			name:      "stored token is expired - generate new token",
			config:    tc,
			mockStore: &mocks.Store{User: user},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID:     "token123",
				Token:  currentToken,
				Expiry: time.Now().Add(-2 * time.Hour),
			}},
			expectedRole: store.RoleUser,
		},
		{
			name:      "stored token is not a valid jwt - generate new token",
			config:    tc,
			mockStore: &mocks.Store{User: user},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID:     "token123",
				Token:  "existing-jwt-token",
				Expiry: futureExpiry,
			}},
			expectedRole: store.RoleUser,
		},
		{
			name:   "stored token predates role and email claims - generate new token",
			config: tc,
			mockStore: &mocks.Store{User: &store.User{
				ID: "user123", Email: "test@example.com", Role: "user",
			}},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID: "token123",
				Token: signedToken(t, tc, &store.Claims{RegisteredClaims: jwt.RegisteredClaims{
					Issuer:    tc.Issuer,
					Subject:   "user123",
					Audience:  jwt.ClaimStrings{"local"},
					ExpiresAt: jwt.NewNumericDate(futureExpiry),
				}}),
				Expiry: futureExpiry,
			}},
			expectedRole: store.RoleUser,
		},
		{
			name:   "stored token has stale role - generate new token",
			config: tc,
			mockStore: &mocks.Store{User: &store.User{
				ID: "user123", Email: "test@example.com", Role: "ADMIN",
			}},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID:     "token123",
				Token:  currentToken,
				Expiry: futureExpiry,
			}},
			expectedRole: store.RoleAdmin,
		},
		{
			name:   "stored token has stale email - generate new token",
			config: tc,
			mockStore: &mocks.Store{User: &store.User{
				ID: "user123", Email: "new@example.com", Role: "user",
			}},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID:     "token123",
				Token:  currentToken,
				Expiry: futureExpiry,
			}},
			expectedRole: store.RoleUser,
		},
		{
			name:      "stored token outlives the configured ttl - generate new token",
			config:    tc,
			mockStore: &mocks.Store{User: user},
			mockAuth: &mocks.Authenticator{Token: &store.TokenRecord{
				ID: "token123",
				Token: signedToken(t, tc, store.NewClaims(&store.TokenConfig{
					Issuer: tc.Issuer, Audience: tc.Audience, TokenTTL: 120 * time.Hour,
				}, "user123", "test@example.com", store.RoleUser, now)),
				Expiry: now.Add(120 * time.Hour),
			}},
			expectedRole: store.RoleUser,
		},
		{
			name:          "save token fails",
			config:        tc,
			mockStore:     &mocks.Store{User: user},
			mockAuth:      &mocks.Authenticator{SaveError: errors.New("failed to save token")},
			expectedError: "failed to save token",
		},
	}

	for _, sc := range testCases {
		t.Run(sc.name, func(t *testing.T) {
			logger := logrus.New()
			logger.SetOutput(os.Stderr)

			helper := NewHelper(sc.mockStore, sc.mockAuth, logger)

			token, err := helper.ManageToken(context.Background(), sc.config, "user123")
			if sc.expectedError != "" {
				require.Error(t, err)
				assert.Equal(t, sc.expectedError, err.Error())
				assert.Nil(t, token)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, token)

			if sc.expectReuse {
				assert.Equal(t, sc.mockAuth.Token.Token, token.AccessToken)
				assert.Nil(t, sc.mockAuth.Saved, "a reused token must not be saved again")
			} else {
				require.NotNil(t, sc.mockAuth.Saved, "a new token must be saved")
				assert.Equal(t, token.AccessToken, sc.mockAuth.Saved.Token)
				assert.Equal(t, token.TokenTTL, sc.mockAuth.Saved.TTL)
			}

			claims, err := validation.ValidateToken(validation.BearerSchema+token.AccessToken, tc)
			require.NoError(t, err)
			assert.Equal(t, "user123", claims.Subject)
			assert.Equal(t, sc.mockStore.User.Email, claims.Email)
			assert.Equal(t, sc.expectedRole, claims.Role)
			assert.Equal(t, jwt.ClaimStrings{"pbac"}, claims.Audience)
			assert.Equal(t, fmt.Sprintf("%d", claims.ExpiresAt.Unix()), token.TokenTTL)
			assert.WithinDuration(t, time.Now().Add(time.Hour), claims.ExpiresAt.Time, 2*time.Minute)
		})
	}
}
