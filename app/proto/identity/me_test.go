package identity

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
)

func TestMe_MissingMetadata(t *testing.T) {
	server := &Server{Logger: logrus.New(), TokenConfig: testTokenConfig()}
	_, err := server.Me(context.Background(), &UserRequest{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing metadata")
}

func TestMe_MissingAuthHeader(t *testing.T) {
	server := &Server{Logger: logrus.New(), TokenConfig: testTokenConfig()}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("other", "value"))
	_, err := server.Me(ctx, &UserRequest{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing authorization header")
}

// validToken mints a signed access token for testUserID using the test key pair.
func validToken(t *testing.T, tc *store.TokenConfig) string {
	t.Helper()
	key, err := os.ReadFile(tc.PrivateKeyPath())
	require.NoError(t, err)
	token, err := store.GenerateToken(logrus.New(), key,
		store.NewClaims(tc, testUserID, testEmail, store.RoleUser, time.Now().UTC()))
	require.NoError(t, err)
	return token.AccessToken
}

func TestMe_StoreError(t *testing.T) {
	tc := testTokenConfig()
	server := &Server{
		Store:       &mocks.Store{Error: errors.New("db down")},
		Logger:      logrus.New(),
		TokenConfig: tc,
	}
	ctx := metadata.NewIncomingContext(context.Background(),
		metadata.Pairs("authorization", "Bearer "+validToken(t, tc)))
	_, err := server.Me(ctx, &UserRequest{})
	require.Error(t, err)
}

func TestMe_UserNotFound(t *testing.T) {
	tc := testTokenConfig()
	server := &Server{
		Store:       &mocks.Store{}, // User is nil
		Logger:      logrus.New(),
		TokenConfig: tc,
	}
	ctx := metadata.NewIncomingContext(context.Background(),
		metadata.Pairs("authorization", "Bearer "+validToken(t, tc)))
	_, err := server.Me(ctx, &UserRequest{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to find user")
}
