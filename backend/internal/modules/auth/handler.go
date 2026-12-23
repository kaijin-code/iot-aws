package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/httpx"
)

type Handler struct {
	svc          *Service
	cookieName   string
	cookieSecure bool
	cookieMaxAge int
}

func NewHandler(svc *Service, cookieName string, cookieSecure bool, ttl time.Duration) *Handler {
	return &Handler{
		svc:          svc,
		cookieName:   cookieName,
		cookieSecure: cookieSecure,
		cookieMaxAge: int(ttl.Seconds()),
	}
}

func (h *Handler) Register(r *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	g := r.Group("/auth")
	g.POST("/login", h.login)
	g.POST("/logout", h.logout)
	g.GET("/me", requireAuth, h.me)
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数不合法")
		return
	}

	user, token, err := h.svc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.Error(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cookieName, token, h.cookieMaxAge, "/", "", h.cookieSecure, true)
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *Handler) logout(c *gin.Context) {
	if token, err := c.Cookie(h.cookieName); err == nil && token != "" {
		_ = h.svc.Logout(c.Request.Context(), token)
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cookieName, "", -1, "/", "", h.cookieSecure, true)
	c.Status(http.StatusNoContent)
}

func (h *Handler) me(c *gin.Context) {
	user, ok := CurrentUser(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
