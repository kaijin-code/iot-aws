package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeSession struct {
	userID    string
	expiresAt time.Time
}

type fakeRepo struct {
	users    map[string]*User
	sessions map[string]fakeSession
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		users:    map[string]*User{},
		sessions: map[string]fakeSession{},
	}
}

func (f *fakeRepo) FindUserByUsername(_ context.Context, username string) (*User, error) {
	u, ok := f.users[username]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *fakeRepo) FindUserBySession(_ context.Context, tokenHash string) (*User, error) {
	s, ok := f.sessions[tokenHash]
	if !ok || !s.expiresAt.After(time.Now()) {
		return nil, ErrNotFound
	}
	for _, u := range f.users {
		if u.ID == s.userID {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeRepo) CreateSession(_ context.Context, tokenHash, userID string, expiresAt time.Time) error {
	f.sessions[tokenHash] = fakeSession{userID: userID, expiresAt: expiresAt}
	return nil
}

func (f *fakeRepo) DeleteSession(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)
	return nil
}

func seedUser(t *testing.T, repo *fakeRepo, username, password, status string, roles ...string) *User {
	t.Helper()
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	u := &User{
		ID:             "user-" + username,
		OrganizationID: "org-1",
		Username:       username,
		DisplayName:    "测试用户",
		PasswordHash:   hash,
		Status:         status,
		Roles:          roles,
	}
	repo.users[username] = u
	return u
}

func TestLoginSuccess(t *testing.T) {
	repo := newFakeRepo()
	seedUser(t, repo, "admin", "secret123", "active", "admin")
	svc := NewService(repo, time.Hour)

	user, token, err := svc.Login(context.Background(), "admin", "secret123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Username != "admin" || token == "" {
		t.Fatalf("unexpected login result: user=%+v token=%q", user, token)
	}
	if _, ok := repo.sessions[HashToken(token)]; !ok {
		t.Error("session should be stored under hashed token")
	}
	if _, ok := repo.sessions[token]; ok {
		t.Error("raw token must not be stored")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	repo := newFakeRepo()
	seedUser(t, repo, "admin", "secret123", "active", "admin")
	svc := NewService(repo, time.Hour)

	_, _, err := svc.Login(context.Background(), "admin", "wrong")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if len(repo.sessions) != 0 {
		t.Error("no session should be created on failed login")
	}
}

func TestLoginUnknownUser(t *testing.T) {
	svc := NewService(newFakeRepo(), time.Hour)
	_, _, err := svc.Login(context.Background(), "nobody", "whatever")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginInactiveUser(t *testing.T) {
	repo := newFakeRepo()
	seedUser(t, repo, "admin", "secret123", "disabled", "admin")
	svc := NewService(repo, time.Hour)

	_, _, err := svc.Login(context.Background(), "admin", "secret123")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestAuthenticateAndLogout(t *testing.T) {
	repo := newFakeRepo()
	seedUser(t, repo, "admin", "secret123", "active", "admin")
	svc := NewService(repo, time.Hour)

	_, token, err := svc.Login(context.Background(), "admin", "secret123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	user, err := svc.Authenticate(context.Background(), token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if user.Username != "admin" {
		t.Errorf("username = %q", user.Username)
	}

	if _, err := svc.Authenticate(context.Background(), "bad-token"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("err = %v, want ErrInvalidCredentials", err)
	}

	if err := svc.Logout(context.Background(), token); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := svc.Authenticate(context.Background(), token); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("token should be invalid after logout, err = %v", err)
	}
}
