// createuser inserts a user with a bcrypt-hashed password (manual provisioning; no public registration).
// Usage: go run ./cmd/createuser -email you@example.com -password 'your-secret'
// Requires DATABASE_URL (or default local swingscore DSN). Prints the new user UUID.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/swingscore/swing-score-api/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	_ = godotenv.Load()
	email := flag.String("email", "", "user email (required)")
	password := flag.String("password", "", "password (required)")
	flag.Parse()
	if strings.TrimSpace(*email) == "" || *password == "" {
		log.Fatal("usage: createuser -email addr -password secret")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://swingscore:swingscore@localhost:5432/swingscore?sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(*password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("bcrypt: %v", err)
	}
	normalized := strings.ToLower(strings.TrimSpace(*email))
	u := models.User{Email: normalized, PasswordHash: string(hash)}
	if err := db.Omit("ID").Create(&u).Error; err != nil {
		log.Fatalf("insert user: %v", err)
	}
	fmt.Println(u.ID.String())
}
