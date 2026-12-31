package middleware

import (
	"github.com/go-chi/cors"
	"github.com/keitahigaki/tfdrift-falco/pkg/api/origins"
)

// NewCORS creates CORS middleware with configurable allowed origins.
// Origins can be set via TFDRIFT_ALLOWED_ORIGINS environment variable (comma-separated).
// Defaults to localhost development origins if not set.
func NewCORS() *cors.Cors {
	allowed := origins.AllowedWithDefaults([]string{
		"http://localhost:5173", "http://localhost:3000", "http://localhost:8080",
	})
	return cors.New(cors.Options{
		AllowedOrigins:   allowed,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	})
}
