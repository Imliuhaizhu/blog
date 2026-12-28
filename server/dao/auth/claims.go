// Package auth 定义登录签发与鉴权中间件共用的 JWT 载荷结构。
package auth

import (
	"github.com/golang-jwt/jwt/v5"
)

// Claims 是写进 JWT 负载的自定义字段：只保存用户 ID 与令牌版本。
// 角色与权限不再写入令牌，由鉴权中间件按 uid 实时加载，角色变更后立即生效。
type Claims struct {
	UID int64 `json:"uid"`
	// Ver 对应账号安全状态表（user_auth_state）里的 token_version，封禁/登出/改密后旧令牌立即失效。
	Ver int `json:"ver,omitempty"`
	jwt.RegisteredClaims
}
