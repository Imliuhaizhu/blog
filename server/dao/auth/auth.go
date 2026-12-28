package auth

import "github.com/gin-gonic/gin"

const loginInfoKey = "loginPayload"

// LoginInfo 是鉴权中间件解析并校验后写入 gin.Context 的登录身份信息。
// Permissions 为 RBAC 权限码集合，IsAdmin 为内置超级管理员标记（直接放行全部权限）。
type LoginInfo struct {
	UID         int64
	IsAdmin     bool
	Permissions map[string]struct{}
}

func Set(c *gin.Context, loginPayload LoginInfo) {
	c.Set(loginInfoKey, loginPayload)
}

func Get(c *gin.Context) (LoginInfo, bool) {
	v, exists := c.Get(loginInfoKey)
	if !exists {
		return LoginInfo{}, false
	}
	loginPayload, ok := v.(LoginInfo)
	if !ok {
		return LoginInfo{}, false
	}
	return loginPayload, true
}

// IsAdmin 判断当前请求的登录用户是否为内置超级管理员。
func IsAdmin(c *gin.Context) bool {
	info, ok := Get(c)
	return ok && info.IsAdmin
}

// HasPermission 判断当前请求是否拥有指定权限码；内置超级管理员始终返回 true。
func HasPermission(c *gin.Context, code string) bool {
	info, ok := Get(c)
	if !ok {
		return false
	}
	if info.IsAdmin {
		return true
	}
	_, granted := info.Permissions[code]
	return granted
}

// HasAnyPermission 判断当前请求是否拥有给定权限码中的任意一个。
func HasAnyPermission(c *gin.Context, codes ...string) bool {
	info, ok := Get(c)
	if !ok {
		return false
	}
	if info.IsAdmin {
		return true
	}
	for _, code := range codes {
		if _, granted := info.Permissions[code]; granted {
			return true
		}
	}
	return false
}

// HasAdminAccess 判断当前用户是否可以进入后台（超级管理员或至少拥有一个菜单/操作权限）。
func HasAdminAccess(c *gin.Context) bool {
	info, ok := Get(c)
	if !ok {
		return false
	}
	return info.IsAdmin || len(info.Permissions) > 0
}
