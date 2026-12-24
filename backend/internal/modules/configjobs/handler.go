package configjobs

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/httpx"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/auth"
	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(api *gin.RouterGroup, requireAuth, requireOperator gin.HandlerFunc) {
	api.POST("/devices/:id/config-jobs", requireAuth, requireOperator, h.create)
	api.GET("/devices/:id/shadow", requireAuth, h.getShadow)
	jobs := api.Group("/config-jobs", requireAuth)
	jobs.GET("", h.list)
	jobs.GET("/:id", h.get)
}

func (h *Handler) create(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	var req DesiredInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数不合法")
		return
	}
	job, err := h.svc.CreateJob(c.Request.Context(), user.OrganizationID, c.Param("id"), user.ID, req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"configJob": job})
}

func (h *Handler) get(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), user.OrganizationID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"configJob": job})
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
	result, err := h.svc.ListJobs(c.Request.Context(), user.OrganizationID, ListFilter{
		Page:     page,
		PageSize: pageSize,
		DeviceID: c.Query("deviceId"),
		Status:   c.Query("status"),
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getShadow(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	doc, err := h.svc.GetShadow(c.Request.Context(), user.OrganizationID, c.Param("id"))
	if err != nil {
		if errors.Is(err, shadowclient.ErrNotFound) {
			httpx.Error(c, http.StatusNotFound, "SHADOW_NOT_FOUND", "该设备暂无 Shadow 文档")
			return
		}
		h.handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shadow": doc})
}

func (h *Handler) handleError(c *gin.Context, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", ve.Message)
	case errors.Is(err, ErrDeviceNotFound):
		httpx.Error(c, http.StatusNotFound, "DEVICE_NOT_FOUND", "设备不存在")
	case errors.Is(err, ErrDeviceDisabled):
		httpx.Error(c, http.StatusConflict, "DEVICE_DISABLED", "设备已停用，不能创建新的配置任务")
	case errors.Is(err, ErrJobNotFound):
		httpx.Error(c, http.StatusNotFound, "CONFIG_JOB_NOT_FOUND", "配置任务不存在")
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
