package business

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/riyadennis/identity-server/app/mocks"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

const (
	adminEmail    = "admin@example.com"
	adminPassword = "s3cret-Admin-pass"
)

func TestBootstrapAdmin(t *testing.T) {
	scenarios := []struct {
		name          string
		email         string
		password      string
		store         *mocks.Store
		expectCreated bool
		expectError   bool
	}{
		{
			name:     "not configured",
			email:    "",
			password: "",
			store:    &mocks.Store{},
		},
		{
			name:        "password missing",
			email:       adminEmail,
			password:    "",
			store:       &mocks.Store{},
			expectError: true,
		},
		{
			name:        "invalid email",
			email:       "not-an-email",
			password:    adminPassword,
			store:       &mocks.Store{},
			expectError: true,
		},
		{
			name:        "lookup fails",
			email:       adminEmail,
			password:    adminPassword,
			store:       &mocks.Store{Error: errors.New("db down")},
			expectError: true,
		},
		{
			name:     "user already exists",
			email:    adminEmail,
			password: adminPassword,
			store:    &mocks.Store{User: &store.User{ID: "existing", Email: adminEmail}},
		},
		{
			name:          "no user with that email (nil result)",
			email:         adminEmail,
			password:      adminPassword,
			store:         &mocks.Store{},
			expectCreated: true,
		},
		{
			name:          "no user with that email (empty result, as MySQL Read returns)",
			email:         "  Admin@Example.com ",
			password:      adminPassword,
			store:         &mocks.Store{User: &store.User{}},
			expectCreated: true,
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := logrus.New()
			logger.SetOutput(&logs)

			created, err := NewHelper(sc.store, &mocks.Authenticator{}, logger).
				BootstrapAdmin(context.Background(), sc.email, sc.password)

			if sc.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, sc.expectCreated, created)
			if sc.password != "" {
				assert.NotContains(t, logs.String(), sc.password, "the admin password must never be logged")
			}

			if !sc.expectCreated {
				assert.Nil(t, sc.store.Inserted)
				return
			}

			u := sc.store.Inserted
			require.NotNil(t, u)
			assert.Equal(t, adminEmail, u.Email)
			assert.Equal(t, store.RoleAdmin, u.Role)
			assert.True(t, u.Active)
			assert.True(t, u.Terms)
			assert.Equal(t, "Admin", u.FirstName)
			assert.Equal(t, "User", u.LastName)
			assert.NotEqual(t, sc.password, u.Password)
			assert.NoError(t, bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(sc.password)))
		})
	}
}

func TestBootstrapAdminIsIdempotent(t *testing.T) {
	st := &mocks.Store{}
	helper := NewHelper(st, &mocks.Authenticator{}, logrus.New())

	created, err := helper.BootstrapAdmin(context.Background(), adminEmail, adminPassword)
	require.NoError(t, err)
	require.True(t, created)

	// the next startup finds the user by email and does nothing
	st.User = &store.User{ID: "admin-id", Email: adminEmail, Role: store.RoleAdmin}
	st.Inserted = nil
	created, err = helper.BootstrapAdmin(context.Background(), adminEmail, adminPassword)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Nil(t, st.Inserted)
}
