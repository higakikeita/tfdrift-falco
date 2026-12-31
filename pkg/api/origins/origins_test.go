package origins

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAllowed_Defaults(t *testing.T) {
	t.Setenv(EnvVar, "")
	t.Setenv(legacyEnvVar, "")
	assert.Equal(t, DefaultOrigins, Allowed())
}

func TestAllowed_EnvVar(t *testing.T) {
	t.Setenv(EnvVar, "https://example.com, https://app.example.com")
	assert.Equal(t, []string{"https://example.com", "https://app.example.com"}, Allowed())
	assert.True(t, IsAllowed("https://app.example.com"))
	assert.False(t, IsAllowed("https://evil.example.com"))
}

func TestAllowed_LegacyFallback(t *testing.T) {
	t.Setenv(EnvVar, "")
	t.Setenv(legacyEnvVar, "https://legacy.example.com")
	assert.Equal(t, []string{"https://legacy.example.com"}, Allowed())
}
