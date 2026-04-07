package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL   string
	Port          string
	CORSOrigins   string
	JWTSecret     string
	JWTExpiry     string // e.g. 168h (7 days)
	FrontendURL   string // no trailing slash; used in password-reset emails
	ResendAPIKey  string
	MailFrom      string // verified sender in Resend
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	return &Config{
		DatabaseURL:  getEnv("DATABASE_URL", "postgres://swingscore:swingscore@localhost:5432/swingscore?sslmode=disable"),
		Port:         getEnv("PORT", "8080"),
		CORSOrigins:  getEnv("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"),
		JWTSecret:    os.Getenv("JWT_SECRET"),
		JWTExpiry:    getEnv("JWT_EXPIRY", "168h"),
		FrontendURL:  strings.TrimRight(os.Getenv("FRONTEND_URL"), "/"),
		ResendAPIKey: os.Getenv("RESEND_API_KEY"),
		MailFrom:     os.Getenv("MAIL_FROM"),
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
