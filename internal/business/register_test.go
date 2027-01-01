package business

import (
	"context"
	"io"
	"testing"

	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// registerStore scripts Read and Insert independently, which the shared
// mocks.Store can't: registration's happy path needs Read to find nobody while
// Insert returns the newly created user. All other Store methods come from the
// embedded mocks.Store as no-ops.
type registerStore struct {
	mocks.Store

	readUser  *store.User
	readErr   error
	created   *store.User
	insertErr error

	inserted     *store.User
	insertCalled bool
}

func (s *registerStore) Read(_ context.Context, _ string) (*store.User, error) {
	return s.readUser, s.readErr
}

func (s *registerStore) Insert(_ context.Context, u *store.User) (*store.User, error) {
	s.insertCalled = true
	s.inserted = u
	return s.created, s.insertErr
}

func testLogger() *logrus.Logger {
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	return logger
}

func TestRegisterCreatesUser(t *testing.T) {
	persisted := &store.User{
		ID:        "generated-id",
		FirstName: "John",
		LastName:  "Doe",
		Email:     "john@example.com",
		Role:      store.RoleUser,
		Active:    true,
	}
	// Read finds nobody: Postgres.Read returns a non-nil empty user on not-found.
	st := &registerStore{readUser: &store.User{}, created: persisted}
	helper := NewHelper(st, &mocks.Authenticator{}, testLogger())

	input := &store.User{
		ID:        "client-supplied-id",
		FirstName: "John",
		LastName:  "Doe",
		Email:     "john@example.com",
		Password:  "plaintext-password",
		Role:      store.RoleAdmin, // must be ignored
		Terms:     true,
	}

	got, err := helper.Register(context.Background(), input)

	require.NoError(t, err)
	assert.Equal(t, persisted, got, "returns the persisted user from Insert")

	require.True(t, st.insertCalled, "Insert must be called")
	assert.Empty(t, st.inserted.ID, "client-supplied id is cleared")
	assert.Equal(t, store.RoleUser, st.inserted.Role, "role is forced to user")
	assert.True(t, st.inserted.Active, "new users are active")
	assert.NotEqual(t, "plaintext-password", st.inserted.Password, "password is not stored in plaintext")
	assert.NoError(t,
		bcrypt.CompareHashAndPassword([]byte(st.inserted.Password), []byte("plaintext-password")),
		"stored password verifies against the plaintext")
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	st := &registerStore{
		readUser: &store.User{ID: "existing-id", Email: "taken@example.com"},
	}
	helper := NewHelper(st, &mocks.Authenticator{}, testLogger())

	input := &store.User{
		FirstName: "Jane",
		LastName:  "Doe",
		Email:     "taken@example.com",
		Password:  "plaintext-password",
		Terms:     true,
	}

	got, err := helper.Register(context.Background(), input)

	require.Error(t, err)
	assert.Nil(t, got)
	assert.False(t, st.insertCalled, "a duplicate email must not be inserted")
}

func TestRegisterRejectsInvalidInput(t *testing.T) {
	st := &registerStore{readUser: &store.User{}}
	helper := NewHelper(st, &mocks.Authenticator{}, testLogger())

	input := &store.User{
		FirstName: "Jane",
		LastName:  "Doe",
		Email:     "jane@example.com",
		Password:  "plaintext-password",
		Terms:     false, // terms not accepted -> ValidateUser fails
	}

	got, err := helper.Register(context.Background(), input)

	require.Error(t, err)
	assert.Nil(t, got)
	assert.False(t, st.insertCalled, "invalid input must not be inserted")
}

func TestRegisterSurfacesReadBackFailure(t *testing.T) {
	// Insert reports success (nil error) but returns no user.
	st := &registerStore{readUser: &store.User{}, created: nil}
	helper := NewHelper(st, &mocks.Authenticator{}, testLogger())

	input := &store.User{
		FirstName: "Jane",
		LastName:  "Doe",
		Email:     "jane@example.com",
		Password:  "plaintext-password",
		Terms:     true,
	}

	got, err := helper.Register(context.Background(), input)

	require.Error(t, err)
	assert.Nil(t, got)
}

func TestRegisterPreservesCreatedBy(t *testing.T) {
	persisted := &store.User{ID: "generated-id", Email: "made@example.com"}
	st := &registerStore{readUser: &store.User{}, created: persisted}
	helper := NewHelper(st, &mocks.Authenticator{}, testLogger())

	input := &store.User{
		FirstName: "Made",
		LastName:  "ByAdmin",
		Email:     "made@example.com",
		Password:  "plaintext-password",
		CreatedBy: "admin-123", // set by the admin createUser path
		Terms:     true,
	}

	_, err := helper.Register(context.Background(), input)

	require.NoError(t, err)
	assert.Equal(t, "admin-123", st.inserted.CreatedBy,
		"the creating admin's id must be recorded, not cleared")
}
