package account

import (
	"blog/dao/rbac"
	"sort"
)

type accountAccess struct {
	IsAdmin        bool
	Role           int32
	Permissions    []string
	HasAdminAccess bool
}

// loadAccountAccess 读取用户 RBAC 身份，组装登录/票据响应需要的兼容字段。
func loadAccountAccess(uid int64) (accountAccess, error) {
	identity, err := rbac.LoadIdentity(uid)
	if err != nil {
		return accountAccess{}, err
	}
	perms := make([]string, 0, len(identity.Permissions))
	for code := range identity.Permissions {
		perms = append(perms, code)
	}
	sort.Strings(perms)
	role := int32(0)
	if identity.IsAdmin {
		role = 1
	}
	return accountAccess{
		IsAdmin:        identity.IsAdmin,
		Role:           role,
		Permissions:    perms,
		HasAdminAccess: identity.IsAdmin || len(perms) > 0,
	}, nil
}
