package devices

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/httpx"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(api *gin.RouterGroup, requireAuth, requireAdmin gin.HandlerFunc) {
	g := api.Group("/devices", requireAuth)
	g.GET("", h.list)
	g.GET("/:id", h.get)
	g.POST("", requireAdmin, h.create)
	g.PATCH("/:id", requireAdmin, h.update)
	g.POST("/:id/disable", requireAdmin, h.disable)
}

func (h *Handler) list(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}

	page, ok := intQuery(c, "page", 1)
	if !ok {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "page 必须是整数")
		return
	}
	pageSize, ok := intQuery(c, "pageSize", 20)
	if !ok {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "pageSize 必须是整数")
		return
	}

	result, err := h.svc.List(c.Request.Context(), user.OrganizationID, ListFilter{
		Page:             page,
		PageSize:         pageSize,
		Code:             c.Query("code"),
		Name:             c.Query("name"),
		DeviceType:       c.Query("deviceType"),
		ConnectionStatus: c.Query("connectionStatus"),
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) get(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	device, err := h.svc.Get(c.Request.Context(), user.OrganizationID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": device})
}

type createRequest struct {
	DeviceCode      string `json:"deviceCode" binding:"required"`
	Name            string `json:"name" binding:"required"`
	DeviceType      string `json:"deviceType" binding:"required"`
	Vendor          string `json:"vendor"`
	Model           string `json:"model"`
	FirmwareVersion string `json:"firmwareVersion"`
	ThingName       string `json:"thingName" binding:"required"`
}

func (h *Handler) create(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数不合法")
		return
	}
	device, err := h.svc.Create(c.Request.Context(), user.OrganizationID, CreateInput{
		DeviceCode:      req.DeviceCode,
		Name:            req.Name,
		DeviceType:      req.DeviceType,
		Vendor:          req.Vendor,
		Model:           req.Model,
		FirmwareVersion: req.FirmwareVersion,
		ThingName:       req.ThingName,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"device": device})
}

type updateRequest struct {
	Name            *string `json:"name"`
	DeviceType      *string `json:"deviceType"`
	Vendor          *string `json:"vendor"`
	Model           *string `json:"model"`
	FirmwareVersion *string `json:"firmwareVersion"`
}

func (h *Handler) update(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数不合法")
		return
	}
	if req.Name == nil && req.DeviceType == nil && req.Vendor == nil && req.Model == nil && req.FirmwareVersion == nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "至少提供一个可修改字段")
		return
	}

	device, err := h.svc.Update(c.Request.Context(), user.OrganizationID, c.Param("id"), UpdateInput{
		Name:            req.Name,
		DeviceType:      req.DeviceType,
		Vendor:          req.Vendor,
		Model:           req.Model,
		FirmwareVersion: req.FirmwareVersion,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": device})
}

func (h *Handler) disable(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	device, err := h.svc.Disable(c.Request.Context(), user.OrganizationID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": device})
}

func (h *Handler) handleError(c *gin.Context, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", ve.Message)
	case errors.Is(err, ErrDuplicateCode):
		httpx.Error(c, http.StatusConflict, "DUPLICATE_DEVICE_CODE", "设备编码已存在")
	case errors.Is(err, ErrDuplicateThingName):
		httpx.Error(c, http.StatusConflict, "DUPLICATE_THING_NAME", "Thing Name 已被其他设备占用")
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "DEVICE_NOT_FOUND", "设备不存在")
	default:
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
	}
}

func intQuery(c *gin.Context, key string, fallback int) (int, bool) {
	raw := c.Query(key)
	if raw == "" {
		return fallback, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return v, true
}
