package graph

import (
	"context"
	"errors"
	"testing"

	"github.com/riyadennis/identity-server/app/gql/graph/model"
	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gatedStore is a configurable Store for exercising the admin-gated resolvers.
// Retrieve always returns the admin so callerIsAdmin passes; the per-operation
// results and errors are set per test.
type gatedStore struct {
	admin         *store.User
	updateRoleErr error
	toggleActive  bool
	toggleErr     error
	listUsers     []*store.User
	listErr       error
	readUser      *store.User // returned by Read during insertUser
	created       *store.User // returned by Insert during insertUser
	insertErr     error
}

func (s *gatedStore) Retrieve(_ context.Context, _ string) (*store.User, error) {
	return s.admin, nil
}

func (s *gatedStore) Read(_ context.Context, _ string) (*store.User, error) {
	if s.readUser == nil {
		return &store.User{}, nil // empty — email not found
	}
	return s.readUser, nil
}

func (s *gatedStore) Insert(_ context.Context, _ *store.User) (*store.User, error) {
	return s.created, s.insertErr
}

func (s *gatedStore) Delete(_ string) (int64, error) { return 0, nil }
func (s *gatedStore) Ping() error                    { return nil }

func (s *gatedStore) UpdateRole(_ context.Context, _, _ string) error {
	return s.updateRoleErr
}

func (s *gatedStore) ListByRole(_ context.Context, _ string) ([]*store.User, error) {
	return s.listUsers, s.listErr
}

func (s *gatedStore) ListAll(_ context.Context) ([]*store.User, error) {
	return s.listUsers, s.listErr
}

func (s *gatedStore) UpdateUser(_ context.Context, _ string, _ *store.User) (*store.User, error) {
	return nil, nil
}

func (s *gatedStore) ToggleActive(_ context.Context, _ string) (bool, error) {
	return s.toggleActive, s.toggleErr
}

func adminUser() *store.User {
	return &store.User{ID: "admin-1", Role: store.RoleAdmin}
}

// --- CreateUser ---

func TestCreateUser_NoAuth(t *testing.T) {
	r := &mutationResolver{newResolver(&mocks.Store{}, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.CreateUser(context.Background(), model.RegisterInput{Email: testEmail})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unauthorized")
}

func TestCreateUser_NotAdmin(t *testing.T) {
	st := &mocks.Store{User: &store.User{ID: "caller-1", Role: store.RoleUser}}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.CreateUser(adminCtx("caller-1"), model.RegisterInput{
		FirstName: "John", LastName: "Doe", Email: testEmail, Password: testPassword, Terms: true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "admin role required")
}

func TestCreateUser_Success(t *testing.T) {
	created := &store.User{ID: "new-1", FirstName: "John", LastName: "Doe", Email: testEmail}
	st := &gatedStore{admin: adminUser(), created: created}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}

	resp, err := r.CreateUser(adminCtx("admin-1"), model.RegisterInput{
		FirstName: "John", LastName: "Doe", Email: testEmail, Password: testPassword, Terms: true,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "new-1", *resp.ID)
	assert.Equal(t, testEmail, *resp.Email)
}

// --- AssignRole ---

func TestAssignRole_NotAdmin(t *testing.T) {
	st := &mocks.Store{User: &store.User{ID: "caller-1", Role: store.RoleUser}}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.AssignRole(adminCtx("caller-1"), "user-1", model.RoleAdmin)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "admin role required")
}

func TestAssignRole_Success(t *testing.T) {
	st := &gatedStore{admin: adminUser()}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	resp, err := r.AssignRole(adminCtx("admin-1"), "user-1", model.RoleAdmin)
	require.NoError(t, err)
	assert.Equal(t, "user-1", resp.UserID)
	assert.Equal(t, model.RoleAdmin, resp.Role)
}

func TestAssignRole_StoreError(t *testing.T) {
	st := &gatedStore{admin: adminUser(), updateRoleErr: errors.New("db down")}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.AssignRole(adminCtx("admin-1"), "user-1", model.RoleAdmin)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to assign role")
}

// --- UserActivation ---

func TestUserActivation_NotAdmin(t *testing.T) {
	st := &mocks.Store{User: &store.User{ID: "caller-1", Role: store.RoleUser}}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.UserActivation(adminCtx("caller-1"), "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "admin role required")
}

func TestUserActivation_Success(t *testing.T) {
	st := &gatedStore{admin: adminUser(), toggleActive: true}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	resp, err := r.UserActivation(adminCtx("admin-1"), "user-1")
	require.NoError(t, err)
	assert.Equal(t, "user-1", resp.UserID)
	assert.True(t, resp.Active)
}

func TestUserActivation_StoreError(t *testing.T) {
	st := &gatedStore{admin: adminUser(), toggleErr: errors.New("db down")}
	r := &mutationResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.UserActivation(adminCtx("admin-1"), "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to toggle user activation")
}

// --- ListUsers ---

func TestListUsers_NotAdmin(t *testing.T) {
	st := &mocks.Store{User: &store.User{ID: "caller-1", Role: store.RoleUser}}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.ListUsers(adminCtx("caller-1"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "admin role required")
}

func TestListUsers_Success(t *testing.T) {
	users := []*store.User{
		{ID: "u1", Email: "a@example.com", FirstName: "A", LastName: "One"},
		{ID: "u2", Email: "b@example.com", FirstName: "B", LastName: "Two"},
	}
	st := &gatedStore{admin: adminUser(), listUsers: users}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	result, err := r.ListUsers(adminCtx("admin-1"))
	require.NoError(t, err)
	require.Len(t, result, 2)
	assert.Equal(t, "u1", result[0].ID)
	assert.Equal(t, "A One", *result[0].Name)
}

func TestListUsers_StoreError(t *testing.T) {
	st := &gatedStore{admin: adminUser(), listErr: errors.New("db down")}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.ListUsers(adminCtx("admin-1"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to list users")
}

// --- ListUsersByRole ---

func TestListUsersByRole_NotAdmin(t *testing.T) {
	st := &mocks.Store{User: &store.User{ID: "caller-1", Role: store.RoleUser}}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.ListUsersByRole(adminCtx("caller-1"), model.RoleUser)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "admin role required")
}

func TestListUsersByRole_Success(t *testing.T) {
	users := []*store.User{{ID: "u1", Email: "a@example.com", FirstName: "A", LastName: "One"}}
	st := &gatedStore{admin: adminUser(), listUsers: users}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	result, err := r.ListUsersByRole(adminCtx("admin-1"), model.RoleUser)
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, "u1", result[0].ID)
}

func TestListUsersByRole_StoreError(t *testing.T) {
	st := &gatedStore{admin: adminUser(), listErr: errors.New("db down")}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.ListUsersByRole(adminCtx("admin-1"), model.RoleUser)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to list users by role")
}

// --- GetUserRole ---

func TestGetUserRole_StoreError(t *testing.T) {
	st := &mocks.Store{Error: errors.New("db down")}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.GetUserRole(context.Background(), "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to retrieve user")
}

func TestGetUserRole_NotFound(t *testing.T) {
	st := &mocks.Store{} // User is nil
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.GetUserRole(context.Background(), "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestGetUserRole_Admin(t *testing.T) {
	st := &mocks.Store{User: &store.User{ID: "user-1", Role: store.RoleAdmin}}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	resp, err := r.GetUserRole(context.Background(), "user-1")
	require.NoError(t, err)
	assert.Equal(t, model.RoleAdmin, resp.Role)
}

// --- Me error branches ---

func TestMe_NoAccessToken(t *testing.T) {
	r := &queryResolver{newResolver(&mocks.Store{}, &mocks.Authenticator{}, tokenConfig())}
	_, err := r.Me(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no access token")
}

func TestMe_StoreError(t *testing.T) {
	st := &mocks.Store{Error: errors.New("db down")}
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	ctx := context.WithValue(adminCtx("user-1"), middleware.AccessTokenKey, "Bearer x")
	_, err := r.Me(ctx)
	require.Error(t, err)
}

func TestMe_UserNotFound(t *testing.T) {
	st := &mocks.Store{} // User is nil
	r := &queryResolver{newResolver(st, &mocks.Authenticator{}, tokenConfig())}
	ctx := context.WithValue(adminCtx("user-1"), middleware.AccessTokenKey, "Bearer x")
	_, err := r.Me(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to find user")
}
