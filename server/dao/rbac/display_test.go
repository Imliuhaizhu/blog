package rbac

import "testing"

// TestResolveDisplayIdentities 测试展示身份解析：显式选择优先，空时回退默认角色，去重并最多取 3 个。
func TestResolveDisplayIdentities(t *testing.T) {
	defaults := []DisplayIdentityItem{
		{RoleID: 1, Name: "超级管理员"},
		{RoleID: 2, Name: "文章写手"},
		{RoleID: 3, Name: "评论审核员"},
		{RoleID: 4, Name: "运营"},
	}
	cases := []struct {
		name     string
		selected []DisplayIdentityItem
		want     []string
	}{
		{
			name:     "显式选择优先于默认",
			selected: []DisplayIdentityItem{{Name: "博客站长"}, {RoleID: 2, Name: "文章写手"}},
			want:     []string{"博客站长", "文章写手"},
		},
		{
			name:     "未选择时回退默认并截断为 3 个",
			selected: nil,
			want:     []string{"超级管理员", "文章写手", "评论审核员"},
		},
		{
			name:     "重复身份去重且空名称忽略",
			selected: []DisplayIdentityItem{{Name: "站长"}, {Name: " 站长 "}, {Name: "  "}, {Name: "主编"}},
			want:     []string{"站长", "主编"},
		},
		{
			name:     "超过 3 个时只取前 3 个",
			selected: []DisplayIdentityItem{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}},
			want:     []string{"A", "B", "C"},
		},
		{
			name:     "默认也为空时返回空列表",
			selected: nil,
			want:     []string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			def := defaults
			if tc.name == "默认也为空时返回空列表" {
				def = nil
			}
			got := resolveDisplayIdentities(tc.selected, def)
			if len(got) != len(tc.want) {
				t.Fatalf("resolveDisplayIdentities() = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("resolveDisplayIdentities() = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// TestDefaultNames 测试默认角色名列表最多返回 3 个。
func TestDefaultNames(t *testing.T) {
	d := DisplayIdentity{Default: []DisplayIdentityItem{
		{RoleID: 1, Name: "超级管理员"},
		{RoleID: 2, Name: "文章写手"},
		{RoleID: 3, Name: "评论审核员"},
		{RoleID: 4, Name: "运营"},
	}}
	got := d.DefaultNames()
	want := []string{"超级管理员", "文章写手", "评论审核员"}
	if len(got) != len(want) {
		t.Fatalf("DefaultNames() = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("DefaultNames() = %v, want %v", got, want)
		}
	}
}
