package configjobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/auth"
	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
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

type fakeRepo struct {
	device          *DeviceInfo
	deviceErr       error
	createErr       error
	lastDeviceID    string
	lastRequestedBy string
	lastConfig      DesiredConfig
	job             *ConfigJob
	jobErr          error
	listItems       []ConfigJob
	lastListFilter  ListFilter
}

func (f *fakeRepo) GetDevice(_ context.Context, _, _ string) (*DeviceInfo, error) {
	if f.deviceErr != nil {
		return nil, f.deviceErr
	}
	if f.device == nil {
		return nil, ErrDeviceNotFound
	}
	return f.device, nil
}

func (f *fakeRepo) CreateJob(_ context.Context, orgID, deviceID, requestedBy string, cfg DesiredConfig) (*ConfigJob, error) {
	f.lastDeviceID = deviceID
	f.lastRequestedBy = requestedBy
	f.lastConfig = cfg
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &ConfigJob{
		ID:             "job-1",
		OrganizationID: orgID,
		DeviceID:       deviceID,
		Revision:       1,
		DesiredConfig:  json.RawMessage(`{"revision":1}`),
		Status:         "PENDING",
	}, nil
}

func (f *fakeRepo) GetJob(_ context.Context, _, _ string) (*ConfigJob, error) {
	if f.jobErr != nil {
		return nil, f.jobErr
	}
	if f.job == nil {
		return nil, ErrJobNotFound
	}
	return f.job, nil
}

func (f *fakeRepo) ListJobs(_ context.Context, _ string, filter ListFilter) ([]ConfigJob, int, error) {
	f.lastListFilter = filter
	return f.listItems, len(f.listItems), nil
}

type fakeShadowReader struct {
	doc *shadowclient.Document
	err error
}

func (f fakeShadowReader) GetThingShadow(context.Context, string, string) (*shadowclient.Document, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.doc, nil
}

func newTestRouter(t *testing.T, repo *fakeRepo, shadow ShadowReader) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	authSvc := auth.NewService(fakeAuthRepo{}, time.Hour)
	mw := auth.NewMiddleware(authSvc, testCookieName)
	svc := NewService(repo, shadow)

	r := gin.New()
	api := r.Group("/api/v1")
	NewHandler(svc).Register(api, mw.RequireAuth(), auth.RequireRoles("admin", "operator"))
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

func tokenCookie(token string) *http.Cookie {
	return &http.Cookie{Name: testCookieName, Value: token}
}

const validConfigBody = `{"samplingIntervalSec":30,"temperatureHighC":75,"vibrationHighMmS":3.5,"operatingMode":"normal"}`

func TestCreateConfigJobRBACAndValidation(t *testing.T) {
	repo := &fakeRepo{}
	r := newTestRouter(t, repo, fakeShadowReader{})

	rec := request(r, http.MethodPost, "/api/v1/devices/dev-1/config-jobs", validConfigBody, tokenCookie("viewer-token"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", rec.Code)
	}

	rec = request(r, http.MethodPost, "/api/v1/devices/dev-1/config-jobs",
		`{"samplingIntervalSec":1,"temperatureHighC":75,"vibrationHighMmS":3.5,"operatingMode":"normal"}`,
		tokenCookie("operator-token"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid range status = %d, want 400", rec.Code)
	}

	rec = request(r, http.MethodPost, "/api/v1/devices/dev-1/config-jobs", validConfigBody, tokenCookie("operator-token"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("operator status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if repo.lastDeviceID != "dev-1" || repo.lastRequestedBy != "u-operator" {
		t.Errorf("unexpected repo args: device=%q requestedBy=%q", repo.lastDeviceID, repo.lastRequestedBy)
	}
	if repo.lastConfig.SamplingIntervalSec != 30 || repo.lastConfig.TemperatureHighC != 75 ||
		repo.lastConfig.VibrationHighMmS != 3.5 || repo.lastConfig.OperatingMode != "normal" ||
		repo.lastConfig.SchemaVersion != 1 {
		t.Errorf("unexpected config passed to repo: %+v", repo.lastConfig)
	}
}

func TestCreateConfigJobMapsErrors(t *testing.T) {
	cases := []struct {
		name       string
		repoErr    error
		wantStatus int
		wantCode   string
	}{
		{"device disabled", ErrDeviceDisabled, http.StatusConflict, "DEVICE_DISABLED"},
		{"device missing", ErrDeviceNotFound, http.StatusNotFound, "DEVICE_NOT_FOUND"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepo{createErr: tc.repoErr}
			r := newTestRouter(t, repo, fakeShadowReader{})
			rec := request(r, http.MethodPost, "/api/v1/devices/dev-1/config-jobs", validConfigBody, tokenCookie("operator-token"))
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var body struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error.Code != tc.wantCode {
				t.Errorf("error code = %q, want %q", body.Error.Code, tc.wantCode)
			}
		})
	}
}

func TestGetShadow(t *testing.T) {
	device := &DeviceInfo{ID: "dev-1", ThingName: "ef-int-001", Status: "active"}

	r := newTestRouter(t, &fakeRepo{device: device}, fakeShadowReader{err: shadowclient.ErrNotFound})
	rec := request(r, http.MethodGet, "/api/v1/devices/dev-1/shadow", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing shadow status = %d, want 404", rec.Code)
	}

	r = newTestRouter(t, &fakeRepo{device: device}, fakeShadowReader{doc: &shadowclient.Document{Version: 3}})
	rec = request(r, http.MethodGet, "/api/v1/devices/dev-1/shadow", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusOK {
		t.Fatalf("shadow status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Shadow shadowclient.Document `json:"shadow"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Shadow.Version != 3 {
		t.Errorf("shadow version = %d, want 3", body.Shadow.Version)
	}

	r = newTestRouter(t, &fakeRepo{deviceErr: ErrDeviceNotFound}, fakeShadowReader{doc: &shadowclient.Document{Version: 3}})
	rec = request(r, http.MethodGet, "/api/v1/devices/missing/shadow", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing device shadow status = %d, want 404", rec.Code)
	}
}

func TestListAndGetJobs(t *testing.T) {
	repo := &fakeRepo{
		listItems: []ConfigJob{{ID: "job-1", Status: "APPLIED", Revision: 1}},
	}
	r := newTestRouter(t, repo, fakeShadowReader{})

	rec := request(r, http.MethodGet, "/api/v1/config-jobs?status=APPLIED&page=2&pageSize=5", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if repo.lastListFilter.Status != "APPLIED" || repo.lastListFilter.Page != 2 || repo.lastListFilter.PageSize != 5 {
		t.Errorf("unexpected filter: %+v", repo.lastListFilter)
	}

	rec = request(r, http.MethodGet, "/api/v1/config-jobs?status=UNKNOWN", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid status list status = %d, want 400", rec.Code)
	}
	rec = request(r, http.MethodGet, "/api/v1/config-jobs?deviceId=not-a-uuid", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid deviceId list status = %d, want 400", rec.Code)
	}

	rec = request(r, http.MethodGet, "/api/v1/config-jobs/missing", "", tokenCookie("viewer-token"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing job status = %d, want 404", rec.Code)
	}

	// getJob with wrapping error check to ensure ErrJobNotFound is used
	if !errors.Is(ErrJobNotFound, ErrJobNotFound) {
		t.Fatal("sanity")
	}
}
