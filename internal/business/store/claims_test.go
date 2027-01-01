package store

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
)

func TestNormaliseRole(t *testing.T) {
	scenarios := map[string]string{
		"":          RoleUser,
		"user":      RoleUser,
		"USER":      RoleUser,
		"admin":     RoleAdmin,
		"ADMIN":     RoleAdmin,
		" Admin ":   RoleAdmin,
		"superuser": RoleUser,
	}
	for in, expected := range scenarios {
		assert.Equal(t, expected, NormaliseRole(in), "role %q", in)
	}
}

func TestIsValidRole(t *testing.T) {
	assert.True(t, IsValidRole(RoleAdmin))
	assert.True(t, IsValidRole(RoleUser))
	assert.False(t, IsValidRole(""))
	assert.False(t, IsValidRole("ADMIN"))
}

func TestNewClaims(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("with audience and ttl", func(t *testing.T) {
		tc := &TokenConfig{Issuer: "identity-server", Audience: "pbac", TokenTTL: 30 * time.Minute}
		c := NewClaims(tc, "user-1", "jane@test.com", "ADMIN", now)

		assert.Equal(t, "jane@test.com", c.Email)
		assert.Equal(t, RoleAdmin, c.Role)
		assert.Equal(t, "identity-server", c.Issuer)
		assert.Equal(t, "user-1", c.Subject)
		assert.Equal(t, jwt.ClaimStrings{"pbac"}, c.Audience)
		assert.Equal(t, now.Unix(), c.IssuedAt.Unix())
		assert.Equal(t, now.Add(30*time.Minute).Unix(), c.ExpiresAt.Unix())
	})

	t.Run("defaults", func(t *testing.T) {
		c := NewClaims(&TokenConfig{}, "user-1", "jane@test.com", "", now)

		assert.Equal(t, RoleUser, c.Role)
		assert.Empty(t, c.Audience)
		assert.Equal(t, now.Add(DefaultTokenTTL).Unix(), c.ExpiresAt.Unix())
	})
}
