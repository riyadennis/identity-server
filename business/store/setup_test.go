package store

import (
	"os"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func TestSetUpPostgres(t *testing.T) {
	// These tests focus on validation errors before attempting database connections
	// to ensure fast execution without network timeouts
	scenarios := []struct {
		name        string
		setupEnv    func()
		expectedErr error
	}{
		{
			name: "missing username",
			setupEnv: func() {
				os.Clearenv()
				_ = os.Setenv("POSTGRES_PASSWORD", "password")
				_ = os.Setenv("POSTGRES_HOST", "localhost")
				_ = os.Setenv("POSTGRES_DATABASE", "identity")
				_ = os.Setenv("POSTGRES_PORT", "3306")
			},
			expectedErr: errEmptyDBUserName,
		},
		{
			name: "missing password",
			setupEnv: func() {
				os.Clearenv()
				_ = os.Setenv("POSTGRES_USERNAME", "root")
				_ = os.Setenv("POSTGRES_HOST", "localhost")
				_ = os.Setenv("POSTGRES_DATABASE", "identity")
				_ = os.Setenv("POSTGRES_PORT", "3306")
			},
			expectedErr: errEmptyDBPassword,
		},
		{
			name: "missing host",
			setupEnv: func() {
				os.Clearenv()
				_ = os.Setenv("POSTGRES_USERNAME", "root")
				_ = os.Setenv("POSTGRES_PASSWORD", "password")
				_ = os.Setenv("POSTGRES_DATABASE", "identity")
				_ = os.Setenv("POSTGRES_PORT", "3306")
			},
			expectedErr: errEmptyDBHost,
		},
		{
			name: "missing database name",
			setupEnv: func() {
				os.Clearenv()
				_ = os.Setenv("POSTGRES_USERNAME", "root")
				_ = os.Setenv("POSTGRES_PASSWORD", "password")
				_ = os.Setenv("POSTGRES_HOST", "localhost")
				_ = os.Setenv("POSTGRES_PORT", "3306")
			},
			expectedErr: errEmptyDBName,
		},
		{
			name: "missing port",
			setupEnv: func() {
				os.Clearenv()
				_ = os.Setenv("POSTGRES_USERNAME", "root")
				_ = os.Setenv("POSTGRES_PASSWORD", "password")
				_ = os.Setenv("POSTGRES_HOST", "localhost")
				_ = os.Setenv("POSTGRES_DATABASE", "identity")
			},
			expectedErr: errEmptyDBPort,
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			// Setup environment variables for this test case
			sc.setupEnv()

			// Execute
			store, auth, err := SetUpPostgres(logrus.New())

			// Assert
			assert.Error(t, err, "Expected error for scenario: %s", sc.name)
			assert.ErrorIs(t, err, sc.expectedErr, "Expected specific error: %v", sc.expectedErr)
			assert.Nil(t, store, "Store should be nil on error")
			assert.Nil(t, auth, "Auth should be nil on error")
		})
	}

	// Cleanup environment
	os.Clearenv()
}

func TestSetUpPostgres_AllMissingEnvVars(t *testing.T) {
	// Clear all environment variables
	os.Clearenv()

	logger := logrus.New()
	store, auth, err := SetUpPostgres(logger)

	assert.Error(t, err)
	assert.Nil(t, store)
	assert.Nil(t, auth)
	assert.Contains(t, err.Error(), "postgres", "Error should mention postgres configuration issue")
}
