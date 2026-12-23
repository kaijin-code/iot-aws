package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/httpx"
)

const contextUserKey = "auth.user"

type Middleware struct {
	svc        *Service
	cookieName string
}

func NewMiddleware(svc *Service, cookieName string) *Middleware {
	return &Middleware{svc: svc, cookieName: cookieName}
}

func (m *Middleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(m.cookieName)
		if err != nil || token == "" {
			httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
			return
		}
		user, err := m.svc.Authenticate(c.Request.Context(), token)
		if err != nil {
			if errors.Is(err, ErrInvalidCredentials) {
				httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "登录已失效，请重新登录")
				return
			}
			httpx.Error(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
			return
		}
		c.Set(contextUserKey, user)
		c.Next()
	}
}

func RequireRoles(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(c *gin.Context) {
		user, ok := CurrentUser(c)
		if !ok {
			httpx.Error(c, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
			return
		}
		for _, role := range user.Roles {
			if _, ok := allowed[role]; ok {
				c.Next()
				return
			}
		}
		httpx.Error(c, http.StatusForbidden, "FORBIDDEN", "没有权限执行该操作")
	}
}

func CurrentUser(c *gin.Context) (*User, bool) {
	v, ok := c.Get(contextUserKey)
	if !ok {
		return nil, false
	}
	user, ok := v.(*User)
	return user, ok
}
