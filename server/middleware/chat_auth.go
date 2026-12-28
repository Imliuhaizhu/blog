package middleware

import (
	"blog/dao/auth"
	"blog/dao/rbac"
	"blog/handler/chat"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const chatUserContextKey = "chatUser"

func abortChat(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{
		"code": status,
		"msg":  msg,
		"data": nil,
	})
}

func loadChatAuth(c *gin.Context) (*auth.Claims, *chat.User, rbac.Identity, bool) {
	token := bearerToken(c)
	if token == "" {
		abortChat(c, http.StatusUnauthorized, "请先登录")
		return nil, nil, rbac.Identity{}, false
	}
	claims, err := auth.ParseToken(token)
	if err != nil {
		abortChat(c, http.StatusUnauthorized, "未登录或登录已过期")
		return nil, nil, rbac.Identity{}, false
	}
	user, err := chat.LoadUserState(claims.UID)
	if err != nil {
		if errors.Is(err, chat.ErrUserNotFound) {
			abortChat(c, http.StatusUnauthorized, "账号不可用")
			return nil, nil, rbac.Identity{}, false
		}
		abortChat(c, http.StatusInternalServerError, "服务暂时不可用")
		return nil, nil, rbac.Identity{}, false
	}
	if user.Deleted {
		abortChat(c, http.StatusUnauthorized, "账号不可用")
		return nil, nil, rbac.Identity{}, false
	}
	if user.IsBannedAt(time.Now()) {
		abortChat(c, http.StatusForbidden, "账号已被封禁")
		return nil, nil, rbac.Identity{}, false
	}
	if claims.Ver != user.TokenVersion {
		abortChat(c, http.StatusUnauthorized, "登录状态已失效，请重新登录")
		return nil, nil, rbac.Identity{}, false
	}
	identity, err := rbac.LoadIdentity(claims.UID)
	if err != nil {
		abortChat(c, http.StatusInternalServerError, "服务暂时不可用")
		return nil, nil, rbac.Identity{}, false
	}
	return claims, user, identity, true
}

func setChatLoginContext(c *gin.Context, claims *auth.Claims, user *chat.User, identity rbac.Identity) {
	auth.Set(c, auth.LoginInfo{
		UID:         claims.UID,
		IsAdmin:     identity.IsAdmin,
		Permissions: identity.Permissions,
	})
	c.Set(chatUserContextKey, user)
}

// ChatAuthRequired 是聊天室 REST 接口的鉴权中间件：校验 JWT、封禁状态与 token_version，
// 失败时返回真实 HTTP 401/403。
func ChatAuthRequired(c *gin.Context) {
	claims, user, identity, ok := loadChatAuth(c)
	if !ok {
		return
	}
	setChatLoginContext(c, claims, user, identity)
	c.Next()
}

// ChatRequirePermission 要求聊天室管理接口调用方拥有给定权限码中的任意一个，
// 内置超级管理员直接放行；失败返回真实 HTTP 403。
func ChatRequirePermission(codes ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, user, identity, ok := loadChatAuth(c)
		if !ok {
			return
		}
		allowed := identity.IsAdmin
		if !allowed {
			for _, code := range codes {
				if _, granted := identity.Permissions[code]; granted {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			abortChat(c, http.StatusForbidden, "无权限执行该操作")
			return
		}
		setChatLoginContext(c, claims, user, identity)
		c.Next()
	}
}
