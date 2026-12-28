package authstate

import (
	"net/http"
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
		{"账号已注销", cacheRecord{deleted: true}, 0, http.StatusUnauthorized, "账号不可用"},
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
