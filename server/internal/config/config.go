package config

import (
	"os"
	"strings"
)

// Config aggregates environment-driven settings.
type Config struct {
	Port        string
	CORSOrigins []string
}

// FromEnv constructs configuration using environment variables.
func FromEnv() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	origins := strings.Split(os.Getenv("CORS_ORIGINS"), ",")
	out := []string{}
	for _, origin := range origins {
		trimmed := strings.TrimSpace(origin)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return Config{
		Port:        port,
		CORSOrigins: out,
	}
}
