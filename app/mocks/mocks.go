package mocks

import (
	"context"

	"github.com/riyadennis/identity-server/internal/business/store"
)

type Store struct {
	Error error
	*store.User
	// Inserted records the last user passed to Insert.
	Inserted *store.User
}

func (s *Store) Insert(_ context.Context, u *store.User) (*store.User, error) {
	s.Inserted = u
	return s.User, s.Error
}

func (s *Store) Read(_ context.Context, _ string) (*store.User, error) {
	return s.User, s.Error
}

func (s *Store) Retrieve(_ context.Context, _ string) (*store.User, error) {
	return s.User, s.Error
}

func (s *Store) Delete(_ string) (int64, error) {
	return 0, s.Error
}

func (s *Store) Ping() error {
	return s.Error
}

func (s *Store) UpdateRole(_ context.Context, _, _ string) error {
	return s.Error
}

func (s *Store) ListByRole(_ context.Context, _ string) ([]*store.User, error) {
	if s.User == nil {
		return nil, s.Error
	}
	return []*store.User{s.User}, s.Error
}

func (s *Store) ListAll(_ context.Context) ([]*store.User, error) {
	if s.User == nil {
		return nil, s.Error
	}
	return []*store.User{s.User}, s.Error
}

func (s *Store) UpdateUser(_ context.Context, _ string, _ *store.User) (*store.User, error) {
	return s.User, s.Error
}

func (s *Store) ToggleActive(_ context.Context, _ string) (bool, error) {
	if s.User != nil {
		return s.User.Active, s.Error
	}
	return false, s.Error
}

type Authenticator struct {
	ReturnVal bool
	Error     error
	Token     *store.TokenRecord
	// FetchError is returned by FetchLoginToken.
	FetchError error
	// SaveError is returned by SaveLoginToken.
	SaveError error
	// Saved records the last token passed to SaveLoginToken.
	Saved *store.TokenRecord
}

func (ma *Authenticator) Authenticate(_, _ string) (bool, error) {
	return ma.ReturnVal, ma.Error
}

func (ma *Authenticator) FetchLoginToken(_ string) (*store.TokenRecord, error) {
	return ma.Token, ma.FetchError
}

func (ma *Authenticator) SaveLoginToken(_ context.Context, t *store.TokenRecord) error {
	if ma.SaveError != nil {
		return ma.SaveError
	}
	ma.Saved = t
	return nil
}
