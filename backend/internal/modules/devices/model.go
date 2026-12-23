package devices

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound           = errors.New("device not found")
	ErrDuplicateCode      = errors.New("device code already exists")
	ErrDuplicateThingName = errors.New("thing name already exists")
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Device struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organizationId"`
	DeviceCode       string    `json:"deviceCode"`
	Name             string    `json:"name"`
	DeviceType       string    `json:"deviceType"`
	Vendor           string    `json:"vendor"`
	Model            string    `json:"model"`
	FirmwareVersion  string    `json:"firmwareVersion"`
	ThingName        string    `json:"thingName"`
	ConnectionStatus string    `json:"connectionStatus"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type CreateInput struct {
	DeviceCode      string
	Name            string
	DeviceType      string
	Vendor          string
	Model           string
	FirmwareVersion string
	ThingName       string
}

type UpdateInput struct {
	Name            *string
	DeviceType      *string
	Vendor          *string
	Model           *string
	FirmwareVersion *string
}

type ListFilter struct {
	Page             int
	PageSize         int
	Code             string
	Name             string
	DeviceType       string
	ConnectionStatus string
}

type ListResult struct {
	Items    []Device `json:"items"`
	Page     int      `json:"page"`
	PageSize int      `json:"pageSize"`
	Total    int      `json:"total"`
}

type Repository interface {
	List(ctx context.Context, orgID string, filter ListFilter) ([]Device, int, error)
	GetByID(ctx context.Context, orgID, id string) (*Device, error)
	Create(ctx context.Context, orgID string, in CreateInput) (*Device, error)
	Update(ctx context.Context, orgID string, d *Device) (*Device, error)
	Disable(ctx context.Context, orgID, id string) (*Device, error)
}
