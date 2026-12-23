package devices

import (
	"context"
	"strings"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, orgID string, filter ListFilter) (ListResult, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	filter.Code = strings.TrimSpace(filter.Code)
	filter.Name = strings.TrimSpace(filter.Name)
	filter.DeviceType = strings.TrimSpace(filter.DeviceType)
	filter.ConnectionStatus = strings.ToUpper(strings.TrimSpace(filter.ConnectionStatus))
	switch filter.ConnectionStatus {
	case "", "ONLINE", "OFFLINE", "UNKNOWN":
	default:
		return ListResult{}, &ValidationError{Field: "connectionStatus", Message: "connectionStatus 只能是 ONLINE、OFFLINE 或 UNKNOWN"}
	}

	items, total, err := s.repo.List(ctx, orgID, filter)
	if err != nil {
		return ListResult{}, err
	}
	if items == nil {
		items = []Device{}
	}
	return ListResult{
		Items:    items,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Total:    total,
	}, nil
}

func (s *Service) Get(ctx context.Context, orgID, id string) (*Device, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) Create(ctx context.Context, orgID string, in CreateInput) (*Device, error) {
	in, err := normalizeCreate(in)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, orgID, in)
}

func (s *Service) Update(ctx context.Context, orgID, id string, in UpdateInput) (*Device, error) {
	device, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}

	if in.Name != nil {
		v, err := validateName(*in.Name)
		if err != nil {
			return nil, err
		}
		device.Name = v
	}
	if in.DeviceType != nil {
		v, err := validateDeviceType(*in.DeviceType)
		if err != nil {
			return nil, err
		}
		device.DeviceType = v
	}
	if in.Vendor != nil {
		v, err := validateOptionalField("vendor", *in.Vendor)
		if err != nil {
			return nil, err
		}
		device.Vendor = v
	}
	if in.Model != nil {
		v, err := validateOptionalField("model", *in.Model)
		if err != nil {
			return nil, err
		}
		device.Model = v
	}
	if in.FirmwareVersion != nil {
		v, err := validateOptionalField("firmwareVersion", *in.FirmwareVersion)
		if err != nil {
			return nil, err
		}
		device.FirmwareVersion = v
	}

	return s.repo.Update(ctx, orgID, device)
}

func (s *Service) Disable(ctx context.Context, orgID, id string) (*Device, error) {
	device, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if device.Status == "disabled" {
		return device, nil
	}
	return s.repo.Disable(ctx, orgID, id)
}
