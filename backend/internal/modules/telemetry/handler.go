package telemetry

import (
	"errors"
	"net/http"
	"strconv"
	"time"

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

func (h *Handler) Register(api *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	api.GET("/devices/:id/telemetry", requireAuth, h.list)
}

func (h *Handler) list(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}

	filter := QueryFilter{
		Page:     1,
		PageSize: 100,
	}
	if page, ok := intQuery(c, "page", 1); !ok {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "page 必须是整数")
		return
	} else {
		filter.Page = page
	}
	if pageSize, ok := intQuery(c, "pageSize", 100); !ok {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "pageSize 必须是整数")
		return
	} else {
		filter.PageSize = pageSize
	}
	if raw := c.Query("from"); raw != "" {
		from, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "from 必须是 RFC3339 时间")
			return
		}
		filter.From = &from
	}
	if raw := c.Query("to"); raw != "" {
		to, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "to 必须是 RFC3339 时间")
			return
		}
		filter.To = &to
	}

	result, err := h.svc.List(c.Request.Context(), user.OrganizationID, c.Param("id"), filter)
	if err != nil {
		var ve *ValidationError
		switch {
		case errors.As(err, &ve):
			httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", ve.Message)
		case errors.Is(err, ErrDeviceNotFound):
			httpx.Error(c, http.StatusNotFound, "DEVICE_NOT_FOUND", "设备不存在")
		default:
			httpx.Error(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
		}
		return
	}
	c.JSON(http.StatusOK, result)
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
