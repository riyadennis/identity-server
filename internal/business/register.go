package business

import (
	"context"
	"errors"

	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/business/validation"
)

var (
	// ErrEmailExists is returned when a user with the given email already exists.
	// Transports map it to their "email already exists" response.
	ErrEmailExists = errors.New("email already exists")

	// ErrReadBack is returned when the store reports a successful insert but
	// returns no user. Transports map it to a server-side failure.
	ErrReadBack = errors.New("user saved but could not be read back")
)

// Register enforces the registration invariants (ordinary user role, active
// account, server-assigned id), hashes the password, and persists the user.
// CreatedBy is left as the caller set it: empty for self-registration, the
// admin's id for admin-initiated creation.
func (h *Helper) Register(ctx context.Context, u *store.User) (*store.User, error) {
	if err := validation.ValidateUser(u); err != nil {
		return nil, err
	}

	existing, err := h.Store.Read(ctx, u.Email)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.Email == u.Email {
		return nil, ErrEmailExists
	}

	hashed, err := EncryptPassword(u.Password)
	if err != nil {
		return nil, err
	}

	u.ID = ""
	u.Role = store.RoleUser
	u.Active = true
	u.Password = hashed

	created, err := h.Store.Insert(ctx, u)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, ErrReadBack
	}

	return created, nil
}
