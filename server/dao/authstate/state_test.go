package authstate

import (
	"blog/dao"
	"blog/dao/model"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestEvaluate(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name   string
		rec    cacheRecord
		ver    int
		status int
		msg    string
	}{
		{"没有状态记录且版本为0", cacheRecord{notFound: true}, 0, 0, ""},
		{"没有状态记录但携带非0版本", cacheRecord{notFound: true}, 1, http.StatusUnauthorized, "登录状态已失效，请重新登录"},
		{"永久封禁", cacheRecord{bannedForever: true}, 0, http.StatusForbidden, "账号已被永久封禁"},
		{"限时封禁未到期", cacheRecord{bannedUntil: &future}, 0, http.StatusForbidden, "账号已被封禁，解除时间：2026-12-26 13:00"},
		{"限时封禁已到期且版本一致", cacheRecord{bannedUntil: &past, tokenVersion: 3}, 3, 0, ""},
		{"令牌版本不一致", cacheRecord{tokenVersion: 3}, 2, http.StatusUnauthorized, "登录状态已失效，请重新登录"},
		{"正常状态", cacheRecord{tokenVersion: 3}, 3, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, msg := evaluate(tc.rec, tc.ver, now)
			if status != tc.status || msg != tc.msg {
				t.Fatalf("got (%d, %q), want (%d, %q)", status, msg, tc.status, tc.msg)
			}
		})
	}
}

func TestRotateTokenVersion(t *testing.T) {
	if err := dao.Open(filepath.Join(t.TempDir(), "authstate.db")); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer dao.Close()
	if err := dao.Migrate(); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := dao.Db.Create(&model.UserAuthState{UserID: 1, TokenVersion: 0}).Error; err != nil {
		t.Fatalf("create auth state error = %v", err)
	}

	v1, err := RotateTokenVersion(1)
	if err != nil || v1 != 1 {
		t.Fatalf("first RotateTokenVersion() = (%d, %v), want (1, nil)", v1, err)
	}
	v2, err := RotateTokenVersion(1)
	if err != nil || v2 != 2 {
		t.Fatalf("second RotateTokenVersion() = (%d, %v), want (2, nil)", v2, err)
	}
	if status, _ := Check(1, v1); status != http.StatusUnauthorized {
		t.Fatalf("old version check status = %d, want 401", status)
	}
	if status, msg := Check(1, v2); status != 0 {
		t.Fatalf("new version check = (%d, %q), want ok", status, msg)
	}

	// 缺少 user_auth_state 记录的历史账号首次登录时自动补建记录。
	v3, err := RotateTokenVersion(2)
	if err != nil || v3 != 1 {
		t.Fatalf("missing state RotateTokenVersion() = (%d, %v), want (1, nil)", v3, err)
	}
	var count int64
	if err := dao.Db.Model(&model.UserAuthState{}).Where("user_id = ?", 2).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("recovered auth state count = %d, err = %v, want 1", count, err)
	}
}
