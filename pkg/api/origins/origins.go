// Package origins is the single source of truth for allowed browser
// origins, shared by HTTP CORS and the WebSocket upgrader.
package origins

import (
	"os"
	"strings"
)

// EnvVar is the documented environment variable for allowed origins
// (comma-separated).
const EnvVar = "TFDRIFT_ALLOWED_ORIGINS"

// legacyEnvVar was previously read only by the WebSocket upgrader; it is
// still honored as a fallback so existing deployments keep working.
const legacyEnvVar = "ALLOWED_ORIGINS"

// DefaultOrigins are the localhost development origins used when neither
// environment variable is set.
// Development servers on other ports must opt in explicitly via
// TFDRIFT_ALLOWED_ORIGINS; the defaults stay same-origin only.
var DefaultOrigins = []string{
	"http://localhost",
	"http://127.0.0.1",
}

// Allowed returns the configured allowed origins, or the defaults.
func Allowed() []string {
	return AllowedWithDefaults(DefaultOrigins)
}

// AllowedWithDefaults returns the configured allowed origins, or the
// transport-specific defaults when nothing is configured. Configuration
// always wins and applies identically to every transport.
func AllowedWithDefaults(defaults []string) []string {
	env := os.Getenv(EnvVar)
	if env == "" {
		env = os.Getenv(legacyEnvVar)
	}
	if env == "" {
		return append([]string(nil), defaults...)
	}
	parts := strings.Split(env, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			origins = append(origins, p)
		}
	}
	return origins
}

// IsAllowed reports whether origin is in the allowed list.
func IsAllowed(origin string) bool {
	for _, allowed := range Allowed() {
		if origin == allowed {
			return true
		}
	}
	return false
}
