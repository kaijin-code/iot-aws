package devices

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fakeRepo struct {
	byID        map[string]*Device
	order       []string
	seq         int
	lastFilter  ListFilter
	lastCreate  CreateInput
	createErr   error
	disableCall int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{byID: map[string]*Device{}}
}

func (f *fakeRepo) seed(d *Device) {
	if d.ID == "" {
		f.seq++
		d.ID = fmt.Sprintf("dev-%d", f.seq)
	}
	if d.OrganizationID == "" {
		d.OrganizationID = "org-1"
	}
	if d.ConnectionStatus == "" {
		d.ConnectionStatus = "UNKNOWN"
	}
	if d.Status == "" {
		d.Status = "active"
	}
	f.byID[d.ID] = d
	f.order = append(f.order, d.ID)
}

func (f *fakeRepo) List(_ context.Context, _ string, filter ListFilter) ([]Device, int, error) {
	f.lastFilter = filter
	items := make([]Device, 0, len(f.order))
	for _, id := range f.order {
		items = append(items, *f.byID[id])
	}
	return items, len(items), nil
}

func (f *fakeRepo) GetByID(_ context.Context, orgID, id string) (*Device, error) {
	d, ok := f.byID[id]
	if !ok || d.OrganizationID != orgID {
		return nil, ErrNotFound
	}
	cp := *d
	return &cp, nil
}

func (f *fakeRepo) Create(_ context.Context, orgID string, in CreateInput) (*Device, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.lastCreate = in
	f.seq++
	d := &Device{
		ID:               fmt.Sprintf("dev-%d", f.seq),
		OrganizationID:   orgID,
		DeviceCode:       in.DeviceCode,
		Name:             in.Name,
		DeviceType:       in.DeviceType,
		Vendor:           in.Vendor,
		Model:            in.Model,
		FirmwareVersion:  in.FirmwareVersion,
		ThingName:        in.ThingName,
		ConnectionStatus: "UNKNOWN",
		Status:           "active",
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}
	f.byID[d.ID] = d
	f.order = append(f.order, d.ID)
	return d, nil
}

func (f *fakeRepo) Update(_ context.Context, orgID string, d *Device) (*Device, error) {
	existing, ok := f.byID[d.ID]
	if !ok || existing.OrganizationID != orgID {
		return nil, ErrNotFound
	}
	cp := *d
	cp.OrganizationID = existing.OrganizationID
	cp.DeviceCode = existing.DeviceCode
	cp.ThingName = existing.ThingName
	cp.ConnectionStatus = existing.ConnectionStatus
	cp.Status = existing.Status
	cp.CreatedAt = existing.CreatedAt
	cp.UpdatedAt = time.Now()
	f.byID[d.ID] = &cp
	out := cp
	return &out, nil
}

func (f *fakeRepo) Disable(_ context.Context, orgID, id string) (*Device, error) {
	f.disableCall++
	d, ok := f.byID[id]
	if !ok || d.OrganizationID != orgID {
		return nil, ErrNotFound
	}
	cp := *d
	cp.Status = "disabled"
	cp.UpdatedAt = time.Now()
	f.byID[id] = &cp
	out := cp
	return &out, nil
}

func validCreateInput() CreateInput {
	return CreateInput{
		DeviceCode:      "DEV-001",
		Name:            "一号温度传感器",
		DeviceType:      "temperature-sensor",
		Vendor:          "Acme",
		Model:           "T-100",
		FirmwareVersion: "1.0.0",
		ThingName:       "ef-sim-temp-001",
	}
}

func TestCreateTrimsAndValidates(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)

	in := validCreateInput()
	in.DeviceCode = "  DEV-001  "
	in.Name = "  一号温度传感器 "
	in.ThingName = " ef-sim-temp-001 "
	d, err := svc.Create(context.Background(), "org-1", in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.DeviceCode != "DEV-001" || d.Name != "一号温度传感器" || d.ThingName != "ef-sim-temp-001" {
		t.Errorf("fields were not trimmed: %+v", d)
	}
	if repo.lastCreate.DeviceCode != "DEV-001" {
		t.Errorf("repo received untrimmed input: %+v", repo.lastCreate)
	}
}

func TestCreateValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CreateInput)
	}{
		{"bad device code", func(in *CreateInput) { in.DeviceCode = "坏 编码" }},
		{"empty device code", func(in *CreateInput) { in.DeviceCode = "   " }},
		{"empty name", func(in *CreateInput) { in.Name = "  " }},
		{"name too long", func(in *CreateInput) { in.Name = strings.Repeat("a", 101) }},
		{"empty device type", func(in *CreateInput) { in.DeviceType = "" }},
		{"thing name with slash", func(in *CreateInput) { in.ThingName = "ef/temp/001" }},
		{"empty thing name", func(in *CreateInput) { in.ThingName = " " }},
		{"vendor too long", func(in *CreateInput) { in.Vendor = strings.Repeat("v", 65) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validCreateInput()
			tc.mutate(&in)
			_, err := NewService(newFakeRepo()).Create(context.Background(), "org-1", in)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
		})
	}
}

func TestCreatePropagatesRepoErrors(t *testing.T) {
	repo := newFakeRepo()
	repo.createErr = ErrDuplicateCode
	_, err := NewService(repo).Create(context.Background(), "org-1", validCreateInput())
	if !errors.Is(err, ErrDuplicateCode) {
		t.Fatalf("err = %v, want ErrDuplicateCode", err)
	}
}

func TestListDefaultsAndValidation(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)

	res, err := svc.List(context.Background(), "org-1", ListFilter{ConnectionStatus: " online "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Page != 1 || res.PageSize != 20 {
		t.Errorf("defaults not applied: page=%d pageSize=%d", res.Page, res.PageSize)
	}
	if repo.lastFilter.ConnectionStatus != "ONLINE" {
		t.Errorf("connection status not normalized: %q", repo.lastFilter.ConnectionStatus)
	}

	res, err = svc.List(context.Background(), "org-1", ListFilter{Page: 2, PageSize: 500})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.PageSize != 100 {
		t.Errorf("pageSize = %d, want clamped 100", res.PageSize)
	}

	_, err = svc.List(context.Background(), "org-1", ListFilter{ConnectionStatus: "busy"})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}

	res, err = svc.List(context.Background(), "org-1", ListFilter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Items == nil {
		t.Error("items should be an empty slice, not nil")
	}
}

func TestUpdatePartial(t *testing.T) {
	repo := newFakeRepo()
	repo.seed(&Device{
		ID: "dev-1", DeviceCode: "DEV-001", Name: "旧名称", DeviceType: "sensor",
		Vendor: "Acme", Model: "T-100", FirmwareVersion: "1.0.0", ThingName: "ef-1",
	})
	svc := NewService(repo)

	newName := "  新名称 "
	d, err := svc.Update(context.Background(), "org-1", "dev-1", UpdateInput{Name: &newName})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Name != "新名称" {
		t.Errorf("name = %q", d.Name)
	}
	if d.DeviceType != "sensor" || d.Vendor != "Acme" || d.ThingName != "ef-1" {
		t.Errorf("untouched fields changed: %+v", d)
	}

	empty := "  "
	if _, err := svc.Update(context.Background(), "org-1", "dev-1", UpdateInput{Name: &empty}); err == nil {
		t.Fatal("expected validation error for empty name")
	}

	if _, err := svc.Update(context.Background(), "org-1", "missing", UpdateInput{Name: &newName}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestDisableIsIdempotent(t *testing.T) {
	repo := newFakeRepo()
	repo.seed(&Device{ID: "dev-1", DeviceCode: "DEV-001", Name: "设备", DeviceType: "sensor", ThingName: "ef-1"})
	svc := NewService(repo)

	d, err := svc.Disable(context.Background(), "org-1", "dev-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Status != "disabled" {
		t.Errorf("status = %q, want disabled", d.Status)
	}
	if repo.disableCall != 1 {
		t.Errorf("disable calls = %d, want 1", repo.disableCall)
	}

	d, err = svc.Disable(context.Background(), "org-1", "dev-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Status != "disabled" || repo.disableCall != 1 {
		t.Errorf("second disable should be a no-op, calls=%d status=%q", repo.disableCall, d.Status)
	}

	if _, err := svc.Disable(context.Background(), "org-1", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
