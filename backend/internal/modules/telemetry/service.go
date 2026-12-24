package telemetry

import "context"

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, orgID, deviceID string, filter QueryFilter) (QueryResult, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 100
	}
	if filter.PageSize > 500 {
		filter.PageSize = 500
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return QueryResult{}, &ValidationError{Field: "from", Message: "from 不能晚于 to"}
	}

	if _, err := s.repo.GetDevice(ctx, orgID, deviceID); err != nil {
		return QueryResult{}, err
	}

	items, total, err := s.repo.QueryTelemetry(ctx, orgID, deviceID, filter)
	if err != nil {
		return QueryResult{}, err
	}
	if items == nil {
		items = []Point{}
	}
	return QueryResult{
		Items:    items,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Total:    total,
	}, nil
}
