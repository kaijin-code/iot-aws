package auth

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrNotFound           = errors.New("not found")
)

type User struct {
	ID             string   `json:"id"`
	OrganizationID string   `json:"organizationId"`
	Username       string   `json:"username"`
	DisplayName    string   `json:"displayName"`
	PasswordHash   string   `json:"-"`
	Status         string   `json:"-"`
	Roles          []string `json:"roles"`
}

type Repository interface {
	FindUserByUsername(ctx context.Context, username string) (*User, error)
	FindUserBySession(ctx context.Context, tokenHash string) (*User, error)
	CreateSession(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error
	DeleteSession(ctx context.Context, tokenHash string) error
}
