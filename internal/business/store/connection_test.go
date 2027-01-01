package store

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	// initialise migration settings.
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func TestConnect(t *testing.T) {
	scenarios := []struct {
		name        string
		dbConn      *DBConnection
		expectedErr error
	}{
		{
			name:        "empty connection",
			dbConn:      nil,
			expectedErr: errInvalidDBConfig,
		},
		{
			name:        "empty user name",
			dbConn:      &DBConnection{},
			expectedErr: errEmptyDBUserName,
		},
		{
			name: "empty password",
			dbConn: &DBConnection{
				User: "test",
			},
			expectedErr: errEmptyDBPassword,
		},
		{
			name: "empty auth host",
			dbConn: &DBConnection{
				User:     "test",
				Password: "testPassword",
			},
			expectedErr: errEmptyDBHost,
		},
		{
			name: "empty auth port",
			dbConn: &DBConnection{
				User:     "test",
				Password: "testPassword",
				Host:     "localhost",
			},
			expectedErr: errEmptyDBPort,
		},
		{
			name: "empty database name",
			dbConn: &DBConnection{
				User:     "test",
				Password: "testPassword",
				Host:     "localhost",
				Port:     "3309",
			},
			expectedErr: errEmptyDBName,
		},
		{
			name: "valid config",
			dbConn: func() *DBConnection {
				_ = os.Setenv("POSTGRES_USERNAME", "root")
				_ = os.Setenv("POSTGRES_PASSWORD", "root")
				_ = os.Setenv("POSTGRES_HOST", "localhost")
				_ = os.Setenv("POSTGRES_DATABASE", "identity")
				_ = os.Setenv("POSTGRES_PORT", "80")
				return NewENVConfig().DB
			}(),
			expectedErr: nil,
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			_, err := ConnectPostgres(sc.dbConn)
			if !errors.Is(err, sc.expectedErr) {
				t.Fatalf("unexpected error, wanted %v, got %v", sc.expectedErr, err)
			}
		})
	}
}

func TestGenerateToken(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(os.Stderr)

	t.Run("invalid key bytes", func(t *testing.T) {
		_, err := GenerateToken(logger, []byte("not valid pem"), &Claims{
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		})
		assert.Error(t, err)
	})

	t.Run("claims without expiry", func(t *testing.T) {
		_, err := GenerateToken(logger, []byte("not valid pem"), &Claims{})
		assert.ErrorIs(t, err, errMissingExpiry)

		_, err = GenerateToken(logger, []byte("not valid pem"), nil)
		assert.ErrorIs(t, err, errMissingExpiry)
	})

	t.Run("valid RSA key generates token", func(t *testing.T) {
		privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
		assert.NoError(t, err)

		privPEM := pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
		})

		expiry := time.Now().Add(1 * time.Hour)
		token, err := GenerateToken(logger, privPEM, &Claims{
			Email: "john@test.com",
			Role:  RoleUser,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(expiry),
				Issuer:    "test-issuer",
				Subject:   "user-123",
			},
		})
		assert.NoError(t, err)
		assert.NotNil(t, token)
		assert.NotEmpty(t, token.AccessToken)
		assert.Equal(t, 200, token.Status)
		assert.Equal(t, "Bearer", token.TokenType)
		assert.Equal(t, fmt.Sprintf("%d", expiry.Unix()), token.TokenTTL)

		// the custom claims are in the signed token
		parsed := &Claims{}
		_, err = jwt.ParseWithClaims(token.AccessToken, parsed, func(*jwt.Token) (interface{}, error) {
			return &privateKey.PublicKey, nil
		})
		assert.NoError(t, err)
		assert.Equal(t, "john@test.com", parsed.Email)
		assert.Equal(t, RoleUser, parsed.Role)
		assert.Equal(t, "user-123", parsed.Subject)
	})
}

func TestNewENVConfigToken(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		t.Setenv("ISSUER", "identity-server")
		t.Setenv("AUDIENCE", "")
		t.Setenv("TOKEN_TTL", "")
		t.Setenv("KEY_PATH", "/var/keys/")

		tc := NewENVConfig().Token
		assert.Equal(t, "identity-server", tc.Issuer)
		assert.Equal(t, DefaultAudience, tc.Audience)
		assert.Equal(t, time.Hour, tc.TokenTTL)
		assert.Equal(t, "/var/keys/private.pem", tc.PrivateKeyPath())
		assert.Equal(t, "/var/keys/public.pem", tc.PublicKeyPath())
	})

	t.Run("from env", func(t *testing.T) {
		t.Setenv("AUDIENCE", "other")
		t.Setenv("TOKEN_TTL", "15m")

		tc := NewENVConfig().Token
		assert.Equal(t, "other", tc.Audience)
		assert.Equal(t, 15*time.Minute, tc.TokenTTL)
	})

	t.Run("invalid ttl falls back to default", func(t *testing.T) {
		t.Setenv("TOKEN_TTL", "one hour")
		assert.Equal(t, DefaultTokenTTL, NewENVConfig().Token.TokenTTL)

		t.Setenv("TOKEN_TTL", "-5m")
		assert.Equal(t, DefaultTokenTTL, NewENVConfig().Token.TokenTTL)
	})
}
