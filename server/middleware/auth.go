package middleware

import (
	"blog/dao/auth"
	"blog/dao/authstate"
	"blog/dao/rbac"
	"blog/helper"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const bearerPrefix = "Bearer "

func bearerToken(c *gin.Context) string {
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, bearerPrefix) {
		return ""
	}
	return strings.TrimSpace(header[len(bearerPrefix):])
}

func loadLoginInfo(uid int64) (auth.LoginInfo, error) {
	identity, err := rbac.LoadIdentity(uid)
	if err != nil {
		return auth.LoginInfo{}, err
	}
	return auth.LoginInfo{
		UID:         uid,
		IsAdmin:     identity.IsAdmin,
		Permissions: identity.Permissions,
	}, nil
}

// AuthRequired 校验请求头 Authorization: Bearer <token>，通过后加载 RBAC 身份写入上下文，
// 后续 handler 可以用 auth.Get / auth.IsAdmin / auth.HasPermission 读取。
func AuthRequired(c *gin.Context) {
	token := bearerToken(c)
	if token == "" {
		helper.Error(c, http.StatusUnauthorized, "请先登录")
		c.Abort()
		return
	}
	claims, err := auth.ParseToken(token)
	if err != nil {
		helper.Error(c, http.StatusUnauthorized, "登录已过期，请重新登录")
		c.Abort()
		return
	}
	// 全局校验封禁状态与 token_version：被封禁账号不能评论、点赞、改资料等。
	if status, msg := authstate.Check(claims.UID, claims.Ver); status != 0 {
		if status == http.StatusInternalServerError {
			helper.Error(c, 1, msg)
		} else {
			helper.Error(c, status, msg)
		}
		c.Abort()
		return
	}
	info, err := loadLoginInfo(claims.UID)
	if err != nil {
		helper.Error(c, 1, "鉴权服务暂时不可用，请稍后重试")
		c.Abort()
		return
	}
	auth.Set(c, info)
	c.Next()
}

// OptionalAuth 尝试解析 Authorization 里的 JWT：解析成功就把登录信息写入上下文，
// 未携带或令牌无效也继续放行，供公开接口判断当前登录用户的状态（例如是否已点赞）。
func OptionalAuth(c *gin.Context) {
	token := bearerToken(c)
	if token == "" {
		c.Next()
		return
	}
	claims, err := auth.ParseToken(token)
	if err == nil {
		// 封禁或令牌失效时按游客处理公开接口，不写入登录信息。
		if status, _ := authstate.Check(claims.UID, claims.Ver); status == 0 {
			if info, err := loadLoginInfo(claims.UID); err == nil {
				auth.Set(c, info)
			}
		}
	}
	c.Next()
}

// RequirePermission 要求当前用户拥有给定权限码中的任意一个；内置超级管理员直接放行。
// 需挂在 AuthRequired 之后。
func RequirePermission(codes ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		info, ok := auth.Get(c)
		if !ok {
			helper.Error(c, http.StatusUnauthorized, "请先登录")
			c.Abort()
			return
		}
		if info.IsAdmin {
			c.Next()
			return
		}
		for _, code := range codes {
			if _, granted := info.Permissions[code]; granted {
				c.Next()
				return
			}
		}
		helper.Error(c, http.StatusForbidden, "无权限执行该操作")
		c.Abort()
	}
}

// RequireAdminAccess 要求当前用户可以访问后台：内置超级管理员或至少拥有一个菜单/操作权限。
func RequireAdminAccess(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, http.StatusUnauthorized, "请先登录")
		c.Abort()
		return
	}
	if info.IsAdmin || len(info.Permissions) > 0 {
		c.Next()
		return
	}
	helper.Error(c, http.StatusForbidden, "需要管理员权限")
	c.Abort()
}
