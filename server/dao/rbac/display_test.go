package rbac

import "testing"

// TestResolveDisplayIdentity 测试身份标识解析：自定义身份优先，空值时回退默认角色身份。
func TestResolveDisplayIdentity(t *testing.T) {
	cases := []struct {
		name            string
		custom          string
		defaultIdentity string
		want            string
	}{
		{"自定义优先", "站长", "超级管理员", "站长"},
		{"自定义为空白时回退默认", "   ", "超级管理员", "超级管理员"},
		{"都没有时为空", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveDisplayIdentity(tc.custom, tc.defaultIdentity); got != tc.want {
				t.Fatalf("resolveDisplayIdentity() = %q, want %q", got, tc.want)
			}
		})
	}
}
