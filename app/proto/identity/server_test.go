package identity

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/metadata"
)

const (
	testEmail    = "john.doe@gmail.com"
	testPassword = "password123"
	testUserID   = "test-user-id"
	testToken    = "test-access-token"
)

func TestNewServer(t *testing.T) {
	// Create a mock database connection
	db, _, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	logger := logrus.New()
	tokenConfig := &store.TokenConfig{
		Issuer:         "test-issuer",
		KeyPath:        "/tmp/keys/",
		PrivateKeyName: "private.pem",
		PublicKeyName:  "public.pem",
	}

	// Test NewServer creates a valid server instance
	server := NewServer(logger, tokenConfig, &mocks.Store{}, &mocks.Authenticator{})

	assert.NotNil(t, server)
	assert.NotNil(t, server.Store)
	assert.NotNil(t, server.Authenticator)
	assert.NotNil(t, server.Logger)
	assert.NotNil(t, server.TokenConfig)
	assert.Equal(t, tokenConfig, server.TokenConfig)
	assert.Equal(t, logger, server.Logger)
}

func TestLogin(t *testing.T) {
	scenarios := []struct {
		name             string
		request          *LoginRequest
		mockStore        store.Store
		mockAuth         store.Authenticator
		expectedError    error
		expectedResponse *LoginResponse
	}{
		{
			name: "invalid email",
			request: func() *LoginRequest {
				// Test with invalid email format
				invalidEmail := "invalid-email"
				password := testPassword
				return &LoginRequest{
					Email:    &invalidEmail,
					Password: &password,
				}
			}(),
			expectedError: errors.New("invalid email"),
		},
		{
			name: "user not found",
			request: func() *LoginRequest {
				// Test with invalid email format
				email := testEmail
				password := testPassword
				return &LoginRequest{
					Email:    &email,
					Password: &password,
				}
			}(),
			mockStore: &mocks.Store{
				Error: errors.New("user not found"),
			},
			expectedError: errors.New("email not found"),
		},
		{
			name: "authentication failed",
			request: func() *LoginRequest {
				// Test with invalid email format
				email := testEmail
				password := testPassword
				return &LoginRequest{
					Email:    &email,
					Password: &password,
				}
			}(),
			mockStore: &mocks.Store{},
			mockAuth: &mocks.Authenticator{
				ReturnVal: false,
				Error:     errors.New("authentication failed"),
			},
			expectedError: errors.New("email not found"),
		},
		{
			name: "success",
			request: func() *LoginRequest {
				// Test with invalid email format
				email := testEmail
				password := testPassword
				return &LoginRequest{
					Email:    &email,
					Password: &password,
				}
			}(),
			mockStore: &mocks.Store{
				User: &store.User{Email: testEmail, Password: testPassword},
			},
			mockAuth: &mocks.Authenticator{
				ReturnVal: true,
				Token: &store.TokenRecord{
					Expiry: time.Now().Add(2 * time.Hour),
					TTL:    "123",
				},
			},
			expectedResponse: func() *LoginResponse {
				status := int32(http.StatusOK)
				exp := time.Now().Add(2 * time.Hour).String()
				tType := "Bearer"
				return &LoginResponse{
					Status:    &status,
					Expiry:    &exp,
					TokenType: &tType,
				}
			}(),
		},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			server := &Server{
				Logger:        logrus.New(),
				Store:         sc.mockStore,
				Authenticator: sc.mockAuth,
				TokenConfig:   testTokenConfig(),
			}
			resp, err := server.Login(context.Background(), sc.request)
			assert.Equal(t, sc.expectedError, err)
			checkResponse(t, sc.expectedResponse, resp)
		})
	}
}

func checkResponse(t *testing.T, expected, actual *LoginResponse) {
	if expected == nil && actual != nil {
		t.Error("unexpected response")
	} else if actual == nil && expected != nil {
		t.Error("expected response but not found")
	} else if expected != nil {
		assert.Equal(t, expected.Status, actual.Status)
		assert.Equal(t, expected.Status, actual.Status)
	}
}

func testTokenConfig() *store.TokenConfig {
	return &store.TokenConfig{
		Issuer:         "test-issuer",
		Audience:       "pbac",
		KeyPath:        "../../../internal/business/validation/testdata/",
		PrivateKeyName: "test_private.pem",
		PublicKeyName:  "test_public.pem",
		TokenTTL:       time.Hour,
	}
}

// A stored token that doesn't verify (e.g. issued before role/email claims existed) is replaced.
func TestLogin_StaleStoredTokenIsReissued(t *testing.T) {
	mockStore := &mocks.Store{
		User: &store.User{
			ID:    testUserID,
			Email: testEmail,
			Role:  "user",
		},
	}

	mockAuth := &mocks.Authenticator{
		ReturnVal: true,
		Token: &store.TokenRecord{
			ID:     "token-id",
			UserID: testUserID,
			Token:  testToken,
			TTL:    "invalid-ttl",
			Expiry: time.Now().Add(120 * time.Hour),
		},
	}

	server := &Server{
		Store:         mockStore,
		Authenticator: mockAuth,
		Logger:        logrus.New(),
		TokenConfig:   testTokenConfig(),
	}

	email := testEmail
	password := testPassword
	resp, err := server.Login(context.Background(), &LoginRequest{
		Email:    &email,
		Password: &password,
	})

	assert.NoError(t, err)
	if assert.NotNil(t, resp) {
		assert.NotEqual(t, testToken, resp.GetAccessToken())
		assert.NotNil(t, mockAuth.Saved)
	}
}

func TestMe(t *testing.T) {
	tc := testTokenConfig()
	key, err := os.ReadFile(tc.PrivateKeyPath())
	assert.NoError(t, err)
	token, err := store.GenerateToken(logrus.New(), key,
		store.NewClaims(tc, testUserID, testEmail, store.RoleUser, time.Now().UTC()))
	assert.NoError(t, err)

	server := &Server{
		Store:       &mocks.Store{User: &store.User{ID: testUserID, Email: testEmail, FirstName: "John", LastName: "Doe"}},
		Logger:      logrus.New(),
		TokenConfig: tc,
	}

	ctx := metadata.NewIncomingContext(context.Background(),
		metadata.Pairs("authorization", "Bearer "+token.AccessToken))
	resp, err := server.Me(ctx, &UserRequest{})
	assert.NoError(t, err)
	if assert.NotNil(t, resp) {
		assert.Equal(t, testEmail, resp.GetEmail())
		assert.Equal(t, "John Doe", resp.GetName())
	}

	_, err = server.Me(metadata.NewIncomingContext(context.Background(),
		metadata.Pairs("authorization", "Bearer not-a-token")), &UserRequest{})
	assert.Error(t, err)
}

func TestMustEmbedUnimplementedIdentityServer(t *testing.T) {
	server := &Server{}

	// Test that this method exists and doesn't panic
	assert.NotPanics(t, func() {
		server.mustEmbedUnimplementedIdentityServer()
	})
}
