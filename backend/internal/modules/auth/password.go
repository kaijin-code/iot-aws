package auth

import "golang.org/x/crypto/bcrypt"

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

const dummyHash = "$2a$10$esQP1oqyHyTzIKIvd9XkJuaOqVpN9OxP43.EOAtWdYR37hcqZ6PpG"
