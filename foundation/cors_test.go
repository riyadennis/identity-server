package foundation

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAllowedOrigins(t *testing.T) {
	defaults := []string{"https://*", "http://*"}

	scenarios := []struct {
		name     string
		value    string
		expected []string
	}{
		{name: "unset keeps defaults", value: "", expected: defaults},
		{name: "only separators keeps defaults", value: " , ,", expected: defaults},
		{name: "single origin", value: "http://localhost:5173", expected: []string{"http://localhost:5173"}},
		{
			name:     "trims and drops blanks",
			value:    " http://localhost:5173 ,, https://example.com ",
			expected: []string{"http://localhost:5173", "https://example.com"},
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			assert.Equal(t, sc.expected, AllowedOrigins(sc.value, defaults))
		})
	}
}
