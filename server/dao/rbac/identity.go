// Package rbac 提供基于角色的权限身份加载与进程内缓存，供鉴权中间件和业务层共用。
package rbac

import (
	"blog/dao"
	"blog/dao/model"
	"errors"
	"sync"
	"time"

	"gorm.io/gorm"
)

const identityCacheTTL = 30 * time.Second

// Identity 是某个用户在 RBAC 体系下的鉴权身份：是否超级管理员 + 拥有的权限码集合。
type Identity struct {
	IsAdmin     bool
	Permissions map[string]struct{}
}

type cacheEntry struct {
	identity Identity
	expires  time.Time
}

var (
	cacheMu sync.RWMutex
	cache   = make(map[int64]cacheEntry)
)

// LoadIdentity 读取用户身份，命中缓存时直接返回，未命中时查库并写入缓存。
func LoadIdentity(uid int64) (Identity, error) {
	now := time.Now()
	cacheMu.RLock()
	entry, ok := cache[uid]
	cacheMu.RUnlock()
	if ok && now.Before(entry.expires) {
		return entry.identity, nil
	}

	identity, err := loadIdentityFromDB(uid)
	if err != nil {
		return Identity{}, err
	}
	cacheMu.Lock()
	cache[uid] = cacheEntry{identity: identity, expires: now.Add(identityCacheTTL)}
	cacheMu.Unlock()
	return identity, nil
}

// IsAdminUser 判断用户是否为启用状态的内置超级管理员；查询失败按非管理员处理。
func IsAdminUser(uid int64) bool {
	identity, err := LoadIdentity(uid)
	return err == nil && identity.IsAdmin
}

func loadIdentityFromDB(uid int64) (Identity, error) {
	identity := Identity{Permissions: make(map[string]struct{})}
	var u model.User
	err := dao.Db.Select("role_ids").Where("id = ?", uid).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return identity, nil
	}
	if err != nil {
		return Identity{}, err
	}
	roleIDs := u.RoleIDList()
	if len(roleIDs) == 0 {
		return identity, nil
	}

	var roles []model.Role
	if err := dao.Db.Select("id, code, status, permission_ids").
		Where("id IN ? AND status = ?", roleIDs, model.RoleStatusEnabled).
		Find(&roles).Error; err != nil {
		return Identity{}, err
	}
	permissionIDSet := make(map[int64]struct{})
	for _, role := range roles {
		if role.Code == model.AdminRoleCode {
			identity.IsAdmin = true
		}
		for _, pid := range role.PermissionIDList() {
			permissionIDSet[pid] = struct{}{}
		}
	}
	if len(permissionIDSet) == 0 {
		return identity, nil
	}
	permissionIDs := make([]int64, 0, len(permissionIDSet))
	for pid := range permissionIDSet {
		permissionIDs = append(permissionIDs, pid)
	}

	var codes []string
	if err := dao.Db.Model(&model.Permission{}).
		Where("id IN ? AND status = ? AND type IN ?", permissionIDs, model.PermissionStatusEnabled,
			[]int8{model.PermissionTypeMenu, model.PermissionTypeOp}).
		Distinct().
		Pluck("code", &codes).Error; err != nil {
		return Identity{}, err
	}
	for _, code := range codes {
		identity.Permissions[code] = struct{}{}
	}
	return identity, nil
}

// InvalidateAll 清空全部身份缓存：角色、角色权限或全量用户角色变更后调用。
func InvalidateAll() {
	cacheMu.Lock()
	cache = make(map[int64]cacheEntry)
	cacheMu.Unlock()
}

// InvalidateUser 清除单个用户的身份缓存：该用户角色变更后调用。
func InvalidateUser(uid int64) {
	cacheMu.Lock()
	delete(cache, uid)
	cacheMu.Unlock()
}
