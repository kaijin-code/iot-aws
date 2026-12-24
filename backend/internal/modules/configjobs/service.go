package configjobs

import (
	"context"
	"errors"
	"strings"

	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
)

type ShadowReader interface {
	GetThingShadow(ctx context.Context, thingName, shadowName string) (*shadowclient.Document, error)
}

type Service struct {
	repo   Repository
	shadow ShadowReader
}

func NewService(repo Repository, shadow ShadowReader) *Service {
	return &Service{repo: repo, shadow: shadow}
}

func (s *Service) CreateJob(ctx context.Context, orgID, deviceID, requestedBy string, in DesiredInput) (*ConfigJob, error) {
	cfg, err := ValidateInput(in)
	if err != nil {
		return nil, err
	}
	return s.repo.CreateJob(ctx, orgID, deviceID, requestedBy, cfg)
}

func (s *Service) GetJob(ctx context.Context, orgID, jobID string) (*ConfigJob, error) {
	return s.repo.GetJob(ctx, orgID, jobID)
}

func (s *Service) ListJobs(ctx context.Context, orgID string, filter ListFilter) (ListResult, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	filter.DeviceID = strings.TrimSpace(filter.DeviceID)
	filter.Status = strings.TrimSpace(filter.Status)
	if filter.DeviceID != "" && !uuidPattern.MatchString(filter.DeviceID) {
		return ListResult{}, &ValidationError{Field: "deviceId", Message: "deviceId 不合法"}
	}
	switch filter.Status {
	case "", "PENDING", "SUBMITTING", "SENT", "APPLIED", "FAILED", "TIMED_OUT", "CANCELLED":
	default:
		return ListResult{}, &ValidationError{Field: "status", Message: "status 不合法"}
	}

	items, total, err := s.repo.ListJobs(ctx, orgID, filter)
	if err != nil {
		return ListResult{}, err
	}
	if items == nil {
		items = []ConfigJob{}
	}
	return ListResult{
		Items:    items,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Total:    total,
	}, nil
}

func (s *Service) GetShadow(ctx context.Context, orgID, deviceID string) (*shadowclient.Document, error) {
	device, err := s.repo.GetDevice(ctx, orgID, deviceID)
	if err != nil {
		return nil, err
	}
	if s.shadow == nil {
		return nil, errors.New("shadow client is not configured")
	}
	return s.shadow.GetThingShadow(ctx, device.ThingName, "config")
}
