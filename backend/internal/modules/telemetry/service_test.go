package telemetry

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepo struct {
	device    *DeviceInfo
	deviceErr error
	points    []Point
	total     int
	lastQuery QueryFilter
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

func (f *fakeRepo) QueryTelemetry(_ context.Context, _, _ string, filter QueryFilter) ([]Point, int, error) {
	f.lastQuery = filter
	return f.points, f.total, nil
}

func TestListDefaultsAndValidation(t *testing.T) {
	repo := &fakeRepo{device: &DeviceInfo{ID: "dev-1"}, points: []Point{{ID: 1}}, total: 1}
	svc := NewService(repo)

	res, err := svc.List(context.Background(), "org-1", "dev-1", QueryFilter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Page != 1 || res.PageSize != 100 || len(res.Items) != 1 || res.Total != 1 {
		t.Errorf("unexpected result: %+v", res)
	}

	res, err = svc.List(context.Background(), "org-1", "dev-1", QueryFilter{Page: 2, PageSize: 1000})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.PageSize != 500 {
		t.Errorf("pageSize = %d, want clamped 500", res.PageSize)
	}

	now := time.Now()
	future := now.Add(time.Hour)
	_, err = svc.List(context.Background(), "org-1", "dev-1", QueryFilter{From: &future, To: &now})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}

	missingRepo := &fakeRepo{}
	_, err = NewService(missingRepo).List(context.Background(), "org-1", "missing", QueryFilter{})
	if !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("err = %v, want ErrDeviceNotFound", err)
	}
}
