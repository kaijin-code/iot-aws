package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

const testCookieName = "edgefleet_session"

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	repo := newFakeRepo()
	seedUser(t, repo, "admin", "secret123", "active", "admin")
	seedUser(t, repo, "viewer", "secret123", "active", "viewer")

	svc := NewService(repo, time.Hour)
	handler := NewHandler(svc, testCookieName, false, time.Hour)
	mw := NewMiddleware(svc, testCookieName)

	r := gin.New()
	api := r.Group("/api/v1")
	handler.Register(api, mw.RequireAuth())
	api.GET("/admin-only", mw.RequireAuth(), RequireRoles("admin"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	return r
}

func request(r http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func loginCookie(t *testing.T, r http.Handler, username, password string) *http.Cookie {
	t.Helper()
	rec := request(r, http.MethodPost, "/api/v1/auth/login",
		`{"username":"`+username+`","password":"`+password+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", rec.Code, rec.Body.String())
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == testCookieName {
			return cookie
		}
	}
	t.Fatal("session cookie not set")
	return nil
}

func TestLoginAndMe(t *testing.T) {
	r := newTestRouter(t)

	rec := request(r, http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"secret123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	var loginBody struct {
		User User `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginBody); err != nil {
		t.Fatalf("decode login body: %v", err)
	}
	if loginBody.User.Username != "admin" || len(loginBody.User.Roles) != 1 || loginBody.User.Roles[0] != "admin" {
		t.Errorf("unexpected login user: %+v", loginBody.User)
	}
	if loginBody.User.PasswordHash != "" {
		t.Error("password hash must not be serialized")
	}

	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == testCookieName {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("session cookie not set")
	}
	if !cookie.HttpOnly || cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("unexpected cookie attributes: HttpOnly=%v Secure=%v SameSite=%v", cookie.HttpOnly, cookie.Secure, cookie.SameSite)
	}

	meRec := request(r, http.MethodGet, "/api/v1/auth/me", "", cookie)
	if meRec.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", meRec.Code, meRec.Body.String())
	}

	unauthRec := request(r, http.MethodGet, "/api/v1/auth/me", "")
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated me status = %d, want 401", unauthRec.Code)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	r := newTestRouter(t)

	rec := request(r, http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"wrong"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != "INVALID_CREDENTIALS" {
		t.Errorf("error code = %q", body.Error.Code)
	}
}

func TestLoginBadRequest(t *testing.T) {
	r := newTestRouter(t)

	rec := request(r, http.MethodPost, "/api/v1/auth/login", `{"username":`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	rec = request(r, http.MethodPost, "/api/v1/auth/login", `{"username":"admin"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing password status = %d, want 400", rec.Code)
	}
}

func TestLogoutInvalidatesSession(t *testing.T) {
	r := newTestRouter(t)
	cookie := loginCookie(t, r, "admin", "secret123")

	logoutRec := request(r, http.MethodPost, "/api/v1/auth/logout", "", cookie)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", logoutRec.Code)
	}

	meRec := request(r, http.MethodGet, "/api/v1/auth/me", "", cookie)
	if meRec.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout status = %d, want 401", meRec.Code)
	}
}

func TestRequireRoles(t *testing.T) {
	r := newTestRouter(t)

	adminCookie := loginCookie(t, r, "admin", "secret123")
	if rec := request(r, http.MethodGet, "/api/v1/admin-only", "", adminCookie); rec.Code != http.StatusNoContent {
		t.Fatalf("admin status = %d, want 204", rec.Code)
	}

	viewerCookie := loginCookie(t, r, "viewer", "secret123")
	if rec := request(r, http.MethodGet, "/api/v1/admin-only", "", viewerCookie); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", rec.Code)
	}
}
