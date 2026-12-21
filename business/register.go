package business

import (
	"context"
	"errors"

	"github.com/riyadennis/identity-server/business/store"
	"github.com/riyadennis/identity-server/business/validation"
)

var (
	errEmailExists = errors.New("email already exists")
	errReadBack    = errors.New("user saved but could not be read back")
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
		return nil, errEmailExists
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
		return nil, errReadBack
	}

	return created, nil
}
