package devices

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/auth"
)

const testCookieName = "edgefleet_session"

type fakeAuthRepo struct{}

func (fakeAuthRepo) FindUserByUsername(context.Context, string) (*auth.User, error) {
	return nil, auth.ErrNotFound
}

func (fakeAuthRepo) FindUserBySession(_ context.Context, tokenHash string) (*auth.User, error) {
	switch tokenHash {
	case auth.HashToken("admin-token"):
		return &auth.User{ID: "u-admin", OrganizationID: "org-1", Username: "admin", Status: "active", Roles: []string{"admin"}}, nil
	case auth.HashToken("operator-token"):
		return &auth.User{ID: "u-operator", OrganizationID: "org-1", Username: "operator", Status: "active", Roles: []string{"operator"}}, nil
	case auth.HashToken("viewer-token"):
		return &auth.User{ID: "u-viewer", OrganizationID: "org-1", Username: "viewer", Status: "active", Roles: []string{"viewer"}}, nil
	default:
		return nil, auth.ErrNotFound
	}
}

func (fakeAuthRepo) CreateSession(context.Context, string, string, time.Time) error { return nil }
func (fakeAuthRepo) DeleteSession(context.Context, string) error                    { return nil }

func newTestRouter(t *testing.T) (*gin.Engine, *fakeRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	devRepo := newFakeRepo()
	authSvc := auth.NewService(fakeAuthRepo{}, time.Hour)
	mw := auth.NewMiddleware(authSvc, testCookieName)

	r := gin.New()
	api := r.Group("/api/v1")
	NewHandler(NewService(devRepo)).Register(api, mw.RequireAuth(), auth.RequireRoles("admin"))
	return r, devRepo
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

func tokenCookie(token string) *http.Cookie {
	return &http.Cookie{Name: testCookieName, Value: token}
}

func createDevicePayload() string {
	return `{"deviceCode":"DEV-001","name":"一号温度传感器","deviceType":"temperature-sensor","vendor":"Acme","model":"T-100","firmwareVersion":"1.0.0","thingName":"ef-sim-temp-001"}`
}

func TestCreateDeviceAsAdmin(t *testing.T) {
	r, _ := newTestRouter(t)

	rec := request(r, http.MethodPost, "/api/v1/devices", createDevicePayload(), tokenCookie("admin-token"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Device Device `json:"device"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Device.DeviceCode != "DEV-001" || body.Device.ThingName != "ef-sim-temp-001" {
		t.Errorf("unexpected device: %+v", body.Device)
	}
	if body.Device.OrganizationID != "org-1" {
		t.Errorf("organization should come from session, got %q", body.Device.OrganizationID)
	}
	if body.Device.ConnectionStatus != "UNKNOWN" || body.Device.Status != "active" {
		t.Errorf("unexpected defaults: %+v", body.Device)
	}
}

func TestCreateDeviceRequiresAdmin(t *testing.T) {
	r, _ := newTestRouter(t)
	for _, token := range []string{"operator-token", "viewer-token"} {
		rec := request(r, http.MethodPost, "/api/v1/devices", createDevicePayload(), tokenCookie(token))
		if rec.Code != http.StatusForbidden {
			t.Errorf("token %s: status = %d, want 403", token, rec.Code)
		}
	}
	rec := request(r, http.MethodPost, "/api/v1/devices", createDevicePayload())
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: status = %d, want 401", rec.Code)
	}
}

func TestCreateDeviceValidationAndConflicts(t *testing.T) {
	r, repo := newTestRouter(t)

	rec := request(r, http.MethodPost, "/api/v1/devices",
		`{"deviceCode":"DEV-002","name":"设备","deviceType":"sensor","thingName":"bad/name"}`,
		tokenCookie("admin-token"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid thingName status = %d, want 400", rec.Code)
	}

	repo.createErr = ErrDuplicateCode
	rec = request(r, http.MethodPost, "/api/v1/devices", createDevicePayload(), tokenCookie("admin-token"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate code status = %d, want 409", rec.Code)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != "DUPLICATE_DEVICE_CODE" {
		t.Errorf("error code = %q", code)
	}

	repo.createErr = ErrDuplicateThingName
	rec = request(r, http.MethodPost, "/api/v1/devices", createDevicePayload(), tokenCookie("admin-token"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate thingName status = %d, want 409", rec.Code)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != "DUPLICATE_THING_NAME" {
		t.Errorf("error code = %q", code)
	}
}

func TestListDevicesAllowsReadOnlyRoles(t *testing.T) {
	r, repo := newTestRouter(t)
	repo.seed(&Device{ID: "dev-1", DeviceCode: "DEV-001", Name: "设备一", DeviceType: "sensor", ThingName: "ef-1"})

	rec := request(r, http.MethodGet, "/api/v1/devices?code=DEV&page=1&pageSize=10", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body ListResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Total != 1 || len(body.Items) != 1 || body.Page != 1 || body.PageSize != 10 {
		t.Errorf("unexpected list result: %+v", body)
	}
	if repo.lastFilter.Code != "DEV" {
		t.Errorf("code filter not passed: %+v", repo.lastFilter)
	}

	rec = request(r, http.MethodGet, "/api/v1/devices?page=abc", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid page status = %d, want 400", rec.Code)
	}
	rec = request(r, http.MethodGet, "/api/v1/devices?connectionStatus=busy", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid connectionStatus status = %d, want 400", rec.Code)
	}
}

func TestGetDevice(t *testing.T) {
	r, repo := newTestRouter(t)
	repo.seed(&Device{ID: "dev-1", DeviceCode: "DEV-001", Name: "设备一", DeviceType: "sensor", ThingName: "ef-1"})

	rec := request(r, http.MethodGet, "/api/v1/devices/dev-1", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = request(r, http.MethodGet, "/api/v1/devices/missing", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404", rec.Code)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != "DEVICE_NOT_FOUND" {
		t.Errorf("error code = %q", code)
	}
}

func TestUpdateDevice(t *testing.T) {
	r, repo := newTestRouter(t)
	repo.seed(&Device{ID: "dev-1", DeviceCode: "DEV-001", Name: "旧名称", DeviceType: "sensor", ThingName: "ef-1"})

	rec := request(r, http.MethodPatch, "/api/v1/devices/dev-1",
		`{"name":"新名称","firmwareVersion":"2.0.0"}`, tokenCookie("admin-token"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Device Device `json:"device"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Device.Name != "新名称" || body.Device.FirmwareVersion != "2.0.0" || body.Device.DeviceType != "sensor" {
		t.Errorf("unexpected updated device: %+v", body.Device)
	}

	rec = request(r, http.MethodPatch, "/api/v1/devices/dev-1", `{}`, tokenCookie("admin-token"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty patch status = %d, want 400", rec.Code)
	}
	rec = request(r, http.MethodPatch, "/api/v1/devices/dev-1", `{"name":"x"}`, tokenCookie("viewer-token"))
	if rec.Code != http.StatusForbidden {
		t.Errorf("viewer patch status = %d, want 403", rec.Code)
	}
}

func TestDisableDevice(t *testing.T) {
	r, repo := newTestRouter(t)
	repo.seed(&Device{ID: "dev-1", DeviceCode: "DEV-001", Name: "设备一", DeviceType: "sensor", ThingName: "ef-1"})

	rec := request(r, http.MethodPost, "/api/v1/devices/dev-1/disable", "", tokenCookie("admin-token"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Device Device `json:"device"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Device.Status != "disabled" {
		t.Errorf("status = %q, want disabled", body.Device.Status)
	}

	rec = request(r, http.MethodPost, "/api/v1/devices/dev-1/disable", "", tokenCookie("operator-token"))
	if rec.Code != http.StatusForbidden {
		t.Errorf("operator disable status = %d, want 403", rec.Code)
	}
	rec = request(r, http.MethodPost, "/api/v1/devices/missing/disable", "", tokenCookie("admin-token"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing disable status = %d, want 404", rec.Code)
	}
}

func errorCode(t *testing.T, body []byte) string {
	t.Helper()
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return payload.Error.Code
}
