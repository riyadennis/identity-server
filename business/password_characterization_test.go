package business

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// These are characterization tests: they lock in the CURRENT behaviour of
// GeneratePassword and EncryptPassword, including behaviours that look like
// bugs. See the "SUSPICIOUS BEHAVIOUR" comments.

// SUSPICIOUS BEHAVIOUR: passwordSeed contains A-Z and a-z, but GeneratePassword
// formats a random number in [0,126] as its decimal string and only appends it
// when that decimal string is a substring of the seed. The letters in the seed
// contain no digits, so letters can NEVER be selected — every generated
// password is composed solely of ASCII digits 0-9.
//
// SUSPICIOUS BEHAVIOUR: the length gate `len(result) >= 15` is checked at the
// top of the loop, but an iteration may append a 1-, 2- or 3-character token
// (e.g. num 123 -> "123", a substring of "0123456789"). So the final length is
// not fixed at 15: it ranges over 15..17 depending on the last append.
func TestGeneratePassword_Characterization(t *testing.T) {
	const iterations = 2000

	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }

	for range iterations {
		p, err := GeneratePassword()
		require.NoError(t, err)

		// Length is between 15 and 17 inclusive (never exactly bounded to 15).
		assert.GreaterOrEqual(t, len(p), 15)
		assert.LessOrEqual(t, len(p), 17)

		// Every character is a digit; no letters ever appear.
		for _, r := range p {
			assert.Truef(t, isDigit(r), "unexpected non-digit %q in generated password %q", r, p)
		}
	}
}

// SUSPICIOUS BEHAVIOUR: EncryptPassword hashes with bcrypt.MinCost (cost 4),
// the weakest cost bcrypt allows, rather than bcrypt.DefaultCost (10). This
// test captures that the stored hash is produced at MinCost.
func TestEncryptPassword_UsesMinCost_Characterization(t *testing.T) {
	hashed, err := EncryptPassword("myS3cretPass")
	require.NoError(t, err)

	cost, err := bcrypt.Cost([]byte(hashed))
	require.NoError(t, err)
	assert.Equal(t, bcrypt.MinCost, cost)
}
