// Package authstate 管理账号级安全状态（user 表中的 token_version、封禁与注销字段）：
// token_version 校验、封禁/注销判断与缓存。供鉴权中间件、登录、账号安全操作和聊天室共用，
// 避免 middleware 反向依赖 handler/chat。
package authstate

import (
	"blog/dao"
	"blog/dao/model"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"gorm.io/gorm"
)

// State 是某个用户的账号安全状态快照；用户不存在时各字段为零值。
type State struct {
	TokenVersion  int
	BannedForever bool
	BannedUntil   *time.Time
	BannedAt      *time.Time
	BanReason     string
	Deleted       bool
}

type cacheRecord struct {
	tokenVersion  int
	bannedForever bool
	bannedUntil   *time.Time
	deleted       bool
	notFound      bool
	expires       time.Time
}

const cacheTTL = 5 * time.Second

var stateCache sync.Map // map[int64]cacheRecord

// Load 读取账号安全状态；用户不存在时返回零值快照。
func Load(uid int64) (State, error) {
	var u model.User
	err := dao.Db.Select("token_version, banned_forever, banned_until, banned_at, ban_reason, deleted_at").
		Where("id = ?", uid).
		First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	return State{
		TokenVersion:  u.TokenVersion,
		BannedForever: u.BannedForever,
		BannedUntil:   u.BannedUntil,
		BannedAt:      u.BannedAt,
		BanReason:     u.BanReason,
		Deleted:       u.DeletedAt != nil && !u.DeletedAt.IsZero(),
	}, nil
}

// Invalidate 清除指定用户的鉴权状态缓存；状态变更后调用以立即生效。
func Invalidate(uid int64) {
	stateCache.Delete(uid)
}

// Check 校验账号封禁状态与 token_version。
// 返回 status=0 表示正常；401 表示令牌版本失效或账号不可用；403 表示账号被封禁；500 表示系统错误。
func Check(uid int64, ver int) (int, string) {
	now := time.Now()
	var rec cacheRecord
	if value, ok := stateCache.Load(uid); ok {
		rec = value.(cacheRecord)
		if !now.Before(rec.expires) {
			stateCache.Delete(uid)
			rec = cacheRecord{}
		}
	}
	if rec.expires.IsZero() {
		var u model.User
		err := dao.Db.Select("token_version, banned_forever, banned_until, deleted_at").
			Where("id = ?", uid).
			First(&u).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rec = cacheRecord{notFound: true, expires: now.Add(cacheTTL)}
		} else if err != nil {
			return http.StatusInternalServerError, "服务暂时不可用"
		} else {
			rec = cacheRecord{
				tokenVersion:  u.TokenVersion,
				bannedForever: u.BannedForever,
				bannedUntil:   u.BannedUntil,
				deleted:       u.DeletedAt != nil && !u.DeletedAt.IsZero(),
				expires:       now.Add(cacheTTL),
			}
		}
		stateCache.Store(uid, rec)
	}
	return evaluate(rec, ver, now)
}

func evaluate(rec cacheRecord, ver int, now time.Time) (int, string) {
	if rec.notFound {
		if ver != 0 {
			return http.StatusUnauthorized, "登录状态已失效，请重新登录"
		}
		return 0, ""
	}
	if rec.deleted {
		return http.StatusUnauthorized, "账号不可用"
	}
	if rec.bannedForever {
		return http.StatusForbidden, "账号已被永久封禁"
	}
	if rec.bannedUntil != nil && now.Before(*rec.bannedUntil) {
		return http.StatusForbidden, fmt.Sprintf("账号已被封禁，解除时间：%s", rec.bannedUntil.Format("2006-01-02 15:04"))
	}
	if rec.tokenVersion != ver {
		return http.StatusUnauthorized, "登录状态已失效，请重新登录"
	}
	return 0, ""
}

// GetTokenVersion 读取用户的令牌版本，用户不存在时返回 0。
func GetTokenVersion(uid int64) int {
	var u model.User
	if err := dao.Db.Select("token_version").Where("id = ?", uid).First(&u).Error; err != nil {
		return 0
	}
	return u.TokenVersion
}

// IncrementTokenVersion 递增令牌版本（登出、改密、重置密码、踢下线、角色变更时使用），
// 让旧 JWT 立即失效。
func IncrementTokenVersion(uid int64) error {
	res := dao.Db.Model(&model.User{}).Where("id = ?", uid).UpdateColumns(map[string]any{
		"token_version": gorm.Expr("token_version + 1"),
		"updated_at":    time.Now(),
	})
	if res.Error != nil {
		return res.Error
	}
	Invalidate(uid)
	return nil
}

// Ban 写入封禁状态并递增 token_version，使旧 JWT 立即失效。
func Ban(uid int64, permanent bool, until *time.Time, reason string, now time.Time) error {
	updates := map[string]any{
		"banned_forever": permanent,
		"banned_at":      now,
		"ban_reason":     reason,
		"token_version":  gorm.Expr("token_version + 1"),
		"updated_at":     now,
	}
	if until != nil {
		updates["banned_until"] = *until
	} else {
		updates["banned_until"] = nil
	}
	if err := dao.Db.Model(&model.User{}).Where("id = ?", uid).UpdateColumns(updates).Error; err != nil {
		return err
	}
	Invalidate(uid)
	return nil
}

// Unban 清除封禁状态，返回是否确实移出了封禁名单；解除后旧令牌仍需重新登录获取新版本。
func Unban(uid int64) (bool, error) {
	var u model.User
	if err := dao.Db.Select("banned_forever, banned_until").Where("id = ?", uid).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if !u.BannedForever && u.BannedUntil == nil {
		return false, nil
	}
	if err := dao.Db.Model(&model.User{}).Where("id = ?", uid).UpdateColumns(map[string]any{
		"banned_forever": false,
		"banned_until":   nil,
		"banned_at":      nil,
		"ban_reason":     "",
		"updated_at":     time.Now(),
	}).Error; err != nil {
		return false, err
	}
	Invalidate(uid)
	return true, nil
}
