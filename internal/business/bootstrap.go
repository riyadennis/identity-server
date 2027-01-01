package business

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/business/validation"
)

const (
	adminFirstName = "Admin"
	adminLastName  = "User"
)

var errEmptyAdminPassword = errors.New("ADMIN_PASSWORD is empty")

// BootstrapAdmin creates an active admin user with the given email and password when no user
// has that email yet. It does nothing when email is empty, so it is safe to call on every startup.
// It reports whether a user was created. The password is never logged.
func (h *Helper) BootstrapAdmin(ctx context.Context, email, password string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return false, nil
	}
	if password == "" {
		return false, errEmptyAdminPassword
	}
	if err := validation.ValidateEmail(email); err != nil {
		return false, fmt.Errorf("invalid ADMIN_EMAIL: %w", err)
	}

	existing, err := h.Store.Read(ctx, email)
	if err != nil {
		return false, fmt.Errorf("failed to look up admin user: %w", err)
	}
	if existing != nil && existing.Email == email {
		h.Logger.Infof("admin bootstrap: a user with email %s already exists, skipping", email)
		return false, nil
	}

	hashed, err := EncryptPassword(password)
	if err != nil {
		return false, fmt.Errorf("failed to hash admin password: %w", err)
	}

	created, err := h.Store.Insert(ctx, &store.User{
		FirstName: adminFirstName,
		LastName:  adminLastName,
		Email:     email,
		Password:  hashed,
		Terms:     true,
		Active:    true,
		Role:      store.RoleAdmin,
	})
	if err != nil {
		return false, fmt.Errorf("failed to create admin user: %w", err)
	}

	id := ""
	if created != nil {
		id = created.ID
	}
	h.Logger.Infof("admin bootstrap: created admin user %s with id %s", email, id)

	return true, nil
}
