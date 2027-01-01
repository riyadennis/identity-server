package graph

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/business/validation"
	"github.com/riyadennis/identity-server/internal/foundation/middleware"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- operationName ---

func TestOperationName(t *testing.T) {
	scenarios := []struct {
		name     string
		req      QLRequest
		expected string
	}{
		{
			name:     "explicit operationName field wins",
			req:      QLRequest{OperationName: "Login", Query: "mutation Something { x }"},
			expected: "Login",
		},
		{
			name:     "parsed from mutation with paren args",
			req:      QLRequest{Query: "mutation Login($e: String) { login }"},
			expected: "Login",
		},
		{
			name:     "parsed from query with brace",
			req:      QLRequest{Query: "query me { id }"},
			expected: "me",
		},
		{
			name:     "parsed from subscription",
			req:      QLRequest{Query: "subscription Updates { event }"},
			expected: "Updates",
		},
		{
			name:     "leading whitespace is trimmed",
			req:      QLRequest{Query: "   query  profile { id }"},
			expected: "profile",
		},
		{
			name:     "no recognised prefix returns empty",
			req:      QLRequest{Query: "{ id }"},
			expected: "",
		},
		{
			name:     "prefix without a delimiter returns empty",
			req:      QLRequest{Query: "mutation Login"},
			expected: "",
		},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			assert.Equal(t, sc.expected, operationName(sc.req))
		})
	}
}

// --- NewServer ---

func TestNewServer_GQL(t *testing.T) {
	srv := NewServer(logrus.New(), "8089", &mocks.Store{}, &mocks.Authenticator{}, tokenConfig())

	require.NotNil(t, srv)
	assert.NotNil(t, srv.Server)
	assert.NotNil(t, srv.Store)
	assert.NotNil(t, srv.Authenticator)
	assert.NotNil(t, srv.Logger)
	assert.NotNil(t, srv.TokenConfig)
	assert.NotNil(t, srv.ServerError)
	assert.NotNil(t, srv.ShutDown)
}

// --- NeedsAuthMiddleWare ---

// authMiddlewareConfig builds an AuthConfig whose keys and audience match the
// token minted by validAuthHeader, so a valid token actually validates.
func authMiddlewareConfig() (middleware.AuthConfig, *store.TokenConfig) {
	tc := tokenConfig()
	tc.Audience = "pbac"
	tc.TokenTTL = time.Hour
	return middleware.AuthConfig{TokenConfig: tc, Logger: logrus.New()}, tc
}

// validAuthHeader mints a non-expired bearer token signed with the test keys.
func validAuthHeader(t *testing.T, tc *store.TokenConfig) string {
	t.Helper()
	key, err := os.ReadFile(tc.PrivateKeyPath())
	require.NoError(t, err)
	tok, err := store.GenerateToken(logrus.New(), key,
		store.NewClaims(tc, "user-1", testEmail, store.RoleUser, time.Now().UTC()))
	require.NoError(t, err)
	return validation.BearerSchema + tok.AccessToken
}

// nextOK records whether the wrapped handler was reached.
func nextOK(reached *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*reached = true
		w.WriteHeader(http.StatusOK)
	})
}

func TestNeedsAuthMiddleWare_InvalidJSON(t *testing.T) {
	ac, _ := authMiddlewareConfig()
	var reached bool
	h := NeedsAuthMiddleWare(ac)(nextOK(&reached))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader("not-json"))
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.False(t, reached, "handler must not run for a malformed request")
}

func TestNeedsAuthMiddleWare_PublicOperationPassesThrough(t *testing.T) {
	ac, _ := authMiddlewareConfig()
	var reached bool
	h := NeedsAuthMiddleWare(ac)(nextOK(&reached))

	// A public operation (Login) should bypass auth entirely, even with no token.
	body := `{"operationName":"Login","query":"mutation Login { login }"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body))
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, reached, "public operation should reach the handler")
}

func TestNeedsAuthMiddleWare_PrivateOperationWithoutToken(t *testing.T) {
	ac, _ := authMiddlewareConfig()
	var reached bool
	h := NeedsAuthMiddleWare(ac)(nextOK(&reached))

	// A private operation with no Authorization header must be rejected by Auth.
	body := `{"operationName":"listUsers","query":"query listUsers { users { id } }"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body))
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.False(t, reached, "private operation without a token must not reach the handler")
}

func TestNeedsAuthMiddleWare_PrivateOperationWithValidToken(t *testing.T) {
	ac, tc := authMiddlewareConfig()
	var reached bool
	h := NeedsAuthMiddleWare(ac)(nextOK(&reached))

	body := `{"operationName":"listUsers","query":"query listUsers { users { id } }"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body))
	req.Header.Set("Authorization", validAuthHeader(t, tc))
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, reached, "private operation with a valid token should reach the handler")
}

// --- Start ---

func TestStart_ListenerError(t *testing.T) {
	srv := NewServer(logrus.New(), "8089", &mocks.Store{}, &mocks.Authenticator{}, tokenConfig())

	// A port outside the valid TCP range cannot be bound, so the listener fails.
	err := srv.Start("999999")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrFailedToStartListener)
}

// stubHTTPServer lets us drive the error returned by Serve without binding a
// real HTTP server; it closes the listener so the ephemeral port is released.
type stubHTTPServer struct {
	serveErr error
}

func (s *stubHTTPServer) Shutdown(_ context.Context) error { return nil }

func (s *stubHTTPServer) Serve(l net.Listener) error {
	_ = l.Close()
	return s.serveErr
}

func TestStart_PublishesServeError(t *testing.T) {
	wantErr := errors.New("serve blew up")
	srv := &Server{
		Server:      &stubHTTPServer{serveErr: wantErr},
		Logger:      logrus.New(),
		ServerError: make(chan error, 1),
	}

	// Start binds an ephemeral port (":0") and returns immediately; the serve
	// error must surface asynchronously on ServerError, not via the return value.
	require.NoError(t, srv.Start("0"))

	select {
	case got := <-srv.ServerError:
		assert.ErrorIs(t, got, wantErr)
	case <-time.After(time.Second):
		t.Fatal("expected serve error on ServerError channel")
	}
}

func TestStart_ServerClosedNotReported(t *testing.T) {
	srv := &Server{
		Server:      &stubHTTPServer{serveErr: http.ErrServerClosed},
		Logger:      logrus.New(),
		ServerError: make(chan error, 1),
	}

	require.NoError(t, srv.Start("0"))

	// A graceful shutdown (http.ErrServerClosed) is expected, so nothing should
	// be published to ServerError.
	select {
	case got := <-srv.ServerError:
		t.Fatalf("did not expect an error, got %v", got)
	case <-time.After(200 * time.Millisecond):
	}
}
