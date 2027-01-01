package business

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Characterization tests for the token-issuing paths: fetchPrivateKey, and the
// error branches of ManageToken and Login that the existing happy-path tests
// don't reach. They lock in CURRENT behaviour, including behaviours flagged as
// SUSPICIOUS.

func newTestLogger() *logrus.Logger {
	logger := logrus.New()
	logger.SetOutput(os.Stderr)
	return logger
}

// keyConfig builds a TokenConfig whose keys live under keyPath (which is used
// as a prefix, so it must end in a path separator).
func keyConfig(keyPath string) *store.TokenConfig {
	return &store.TokenConfig{
		Issuer:         "test-issuer",
		Audience:       "pbac",
		KeyPath:        keyPath,
		PrivateKeyName: "private.pem",
		PublicKeyName:  "public.pem",
	}
}

// SUSPICIOUS BEHAVIOUR: fetchPrivateKey only checks whether the PRIVATE key file
// exists. When it is missing it silently generates a brand-new RSA keypair. Any
// token previously signed with an old key can no longer be verified, and two
// concurrent logins could race to generate/overwrite the files. It also never
// checks the public key, so a present-but-stale public key is left untouched.
func TestFetchPrivateKey_Characterization(t *testing.T) {
	t.Run("generates a new keypair when the private key is missing", func(t *testing.T) {
		dir := t.TempDir()
		privPath := filepath.Join(dir, "private.pem")
		pubPath := filepath.Join(dir, "public.pem")

		// Neither file exists yet.
		require.NoFileExists(t, privPath)

		key, err := fetchPrivateKey(privPath, pubPath)
		require.NoError(t, err)
		assert.NotEmpty(t, key)

		// Side effect: both key files are created on disk.
		assert.FileExists(t, privPath)
		assert.FileExists(t, pubPath)
	})

	t.Run("reads an existing private key without regenerating it", func(t *testing.T) {
		dir := t.TempDir()
		privPath := filepath.Join(dir, "private.pem")
		pubPath := filepath.Join(dir, "public.pem")
		require.NoError(t, os.WriteFile(privPath, []byte("existing-key-bytes"), 0o600))

		key, err := fetchPrivateKey(privPath, pubPath)
		require.NoError(t, err)

		// Returned verbatim; no public key is created because the private key existed.
		assert.Equal(t, []byte("existing-key-bytes"), key)
		assert.NoFileExists(t, pubPath)
	})

	t.Run("returns an error when the missing key cannot be generated", func(t *testing.T) {
		dir := t.TempDir()
		// The parent directory does not exist, so os.Create inside GenerateKeys fails.
		privPath := filepath.Join(dir, "missing-subdir", "private.pem")
		pubPath := filepath.Join(dir, "missing-subdir", "public.pem")

		key, err := fetchPrivateKey(privPath, pubPath)
		assert.Error(t, err)
		assert.Nil(t, key)
	})
}

func TestManageToken_TokenPathErrors_Characterization(t *testing.T) {
	user := &store.User{ID: "user123", Email: "test@example.com", Role: "user"}

	t.Run("FetchLoginToken error is propagated", func(t *testing.T) {
		auth := &mocks.Authenticator{FetchError: errors.New("fetch failed")}
		helper := NewHelper(&mocks.Store{User: user}, auth, newTestLogger())

		token, err := helper.ManageToken(context.Background(), testTokenConfig(), "user123")
		require.Error(t, err)
		assert.EqualError(t, err, "fetch failed")
		assert.Nil(t, token)
	})

	t.Run("fetchPrivateKey failure (keys cannot be loaded) is propagated", func(t *testing.T) {
		// KeyPath points at a non-existent subdirectory, so key generation fails.
		badPath := filepath.Join(t.TempDir(), "missing-subdir") + string(os.PathSeparator)
		helper := NewHelper(&mocks.Store{User: user}, &mocks.Authenticator{}, newTestLogger())

		token, err := helper.ManageToken(context.Background(), keyConfig(badPath), "user123")
		require.Error(t, err)
		assert.Nil(t, token)
	})

	t.Run("GenerateToken failure on non-PEM key material is propagated", func(t *testing.T) {
		// The private key exists but is not a valid PEM key, so signing fails to
		// parse it. fetchPrivateKey returns the garbage happily; GenerateToken rejects it.
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "private.pem"), []byte("not-a-pem-key"), 0o600))
		keyPath := dir + string(os.PathSeparator)

		helper := NewHelper(&mocks.Store{User: user}, &mocks.Authenticator{}, newTestLogger())

		token, err := helper.ManageToken(context.Background(), keyConfig(keyPath), "user123")
		require.Error(t, err)
		assert.Nil(t, token)
	})
}

// Login should surface any error from ManageToken after credentials validate.
func TestLogin_ManageTokenError_Characterization(t *testing.T) {
	badPath := filepath.Join(t.TempDir(), "missing-subdir") + string(os.PathSeparator)

	mockStore := &mocks.Store{User: &store.User{ID: "user123", Email: "test@example.com", Role: "user"}}
	mockAuth := &mocks.Authenticator{ReturnVal: true}
	helper := NewHelper(mockStore, mockAuth, newTestLogger())

	token, err := helper.Login(context.Background(), keyConfig(badPath), "test@example.com", "correctpassword")
	require.Error(t, err)
	assert.Nil(t, token)
}
