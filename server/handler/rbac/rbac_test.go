package rbac

import (
	"blog/dao/model"
	"testing"
)

// TestNextCustomCode 测试自定义角色编码生成：取已有 custom_N 的最大编号 + 1。
func TestNextCustomCode(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{"空列表从1开始", "", "custom_1"},
		{"已有1和3取最大值加一", "custom_1,custom_3,custom_2", "custom_4"},
		{"忽略内置admin", "admin", "custom_1"},
	}
	// 逐个用例跑子测试，子测试名就用用例的 name
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := nextCustomCode(splitCodes(tc.code))
			if got != tc.want {
				t.Fatalf("nextCustomCode() = %q, want %q", got, tc.want)
			}
		})
	}
}

// splitCodes 是测试辅助函数：把逗号分隔的字符串切成切片。
// 手写实现只是为了不额外引入 strings 依赖，专注测试 nextCustomCode 本身。
func splitCodes(raw string) []string {
	if raw == "" {
		return nil
	}
	var result []string
	start := 0
	for i := 0; i <= len(raw); i++ {
		// 遇到逗号或字符串结尾，就截取一段
		if i == len(raw) || raw[i] == ',' {
			result = append(result, raw[start:i])
			start = i + 1
		}
	}
	return result
}

// TestResolveGrantablePermissionIDs 测试角色权限勾选校验：
// 目录节点会被忽略；勾选操作节点会自动补齐所属菜单；未知节点报错；空勾选返回空集合。
func TestResolveGrantablePermissionIDs(t *testing.T) {
	// 构造一棵小权限树：目录1 -> 菜单11 -> 操作101、102
	all := []model.Permission{
		{ID: 1, ParentID: 0, Code: "dir:content", Type: model.PermissionTypeDir},
		{ID: 11, ParentID: 1, Code: "menu:article", Type: model.PermissionTypeMenu},
		{ID: 101, ParentID: 11, Code: "article:list", Type: model.PermissionTypeOp},
		{ID: 102, ParentID: 11, Code: "article:create", Type: model.PermissionTypeOp},
	}

	// 传了目录1和操作101：目录被忽略，操作101自动补上父菜单11，最终是 [11, 101]
	got, err := resolveGrantablePermissionIDs(all, []int64{1, 101})
	if err != nil {
		t.Fatalf("resolveGrantablePermissionIDs() error = %v", err)
	}
	want := []int64{11, 101}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("resolveGrantablePermissionIDs() = %v, want %v", got, want)
	}

	// 传不存在的节点 999，应返回错误
	if _, err := resolveGrantablePermissionIDs(all, []int64{999}); err == nil {
		t.Fatal("未知权限节点应返回错误")
	}

	// 什么都不传，应返回空集合且不报错
	got, err = resolveGrantablePermissionIDs(all, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("空勾选应返回空集合，got=%v err=%v", got, err)
	}
}

// TestBuildPermissionTree 测试权限树组装：目录 -> 菜单 -> 操作 的层级与顺序是否正确。
func TestBuildPermissionTree(t *testing.T) {
	rows := []model.Permission{
		{ID: 1, ParentID: 0, Code: "dir:content", Name: "内容管理", Type: model.PermissionTypeDir, Sort: 10},
		{ID: 11, ParentID: 1, Code: "menu:article", Name: "文章管理", Type: model.PermissionTypeMenu, Path: "/admin/articles", Sort: 10},
		{ID: 101, ParentID: 11, Code: "article:list", Name: "查看文章列表", Type: model.PermissionTypeOp, Sort: 10},
		{ID: 102, ParentID: 11, Code: "article:create", Name: "新建文章", Type: model.PermissionTypeOp, Sort: 20},
	}

	tree := buildPermissionTree(rows)
	// 顶层应该只有 1 个目录
	if len(tree) != 1 {
		t.Fatalf("顶层目录数 = %d, want 1", len(tree))
	}
	// 目录下有 1 个菜单，菜单下有 2 个操作
	if len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 2 {
		t.Fatalf("树层级不正确: %+v", tree[0])
	}
	// 操作节点顺序应保持输入的 sort 顺序：article:list 在前
	if tree[0].Children[0].Children[0].Code != "article:list" {
		t.Fatalf("操作节点顺序不正确: %+v", tree[0].Children[0].Children)
	}
}

// TestValidateRoleText 测试角色名称/说明的校验：空名称报错、合法通过、超长报错。
func TestValidateRoleText(t *testing.T) {
	// 空名称应报错
	if err := validateRoleText("", ""); err == nil {
		t.Fatal("空名称应报错")
	}
	// 合法内容不应报错
	if err := validateRoleText("评论审核员", "负责评论审核"); err != nil {
		t.Fatalf("合法名称不应报错: %v", err)
	}
	// 造一个刚好超过长度上限的中文名称，应报错
	longName := make([]rune, maxRoleNameRunes+1)
	for i := range longName {
		longName[i] = '角'
	}
	if err := validateRoleText(string(longName), ""); err == nil {
		t.Fatal("超长名称应报错")
	}
}

// TestValidatePermissionInput 测试权限节点字段校验：合法节点通过并去除首尾空白，
// 目录不保留路由，菜单必须有以 / 开头的路由，操作不保留路由，非法标识/类型/父节点报错。
func TestValidatePermissionInput(t *testing.T) {
	// 合法操作节点：首尾空白被去掉，路由被清空
	got, err := validatePermissionInput(model.PermissionTypeOp, 11, " music:manage ", " 管理背景音乐 ", "/ignored", " 控制背景音乐播放 ")
	if err != nil {
		t.Fatalf("合法操作节点不应报错: %v", err)
	}
	if got.Code != "music:manage" || got.Name != "管理背景音乐" || got.Path != "" || got.Description != "控制背景音乐播放" {
		t.Fatalf("规范化结果不正确: %+v", got)
	}

	// 目录节点有父节点应报错
	if _, err := validatePermissionInput(model.PermissionTypeDir, 1, "dir:music", "音乐管理", "", ""); err == nil {
		t.Fatal("目录节点指定父节点应报错")
	}
	// 菜单节点缺少路由或以 / 开头之外的形式应报错
	if _, err := validatePermissionInput(model.PermissionTypeMenu, 1, "menu:music", "音乐管理", "", ""); err == nil {
		t.Fatal("菜单节点缺少路由应报错")
	}
	if _, err := validatePermissionInput(model.PermissionTypeMenu, 1, "menu:music", "音乐管理", "admin/music", ""); err == nil {
		t.Fatal("菜单路由不以 / 开头应报错")
	}
	// 菜单节点未选父节点应报错
	if _, err := validatePermissionInput(model.PermissionTypeMenu, 0, "menu:music", "音乐管理", "/admin/music", ""); err == nil {
		t.Fatal("菜单节点缺少父节点应报错")
	}
	// 操作节点未选父节点应报错
	if _, err := validatePermissionInput(model.PermissionTypeOp, 0, "music:manage", "管理背景音乐", "", ""); err == nil {
		t.Fatal("操作节点缺少父节点应报错")
	}
	// 非法权限标识应报错
	for _, code := range []string{"", "music manage", ":music", "音乐管理"} {
		if _, err := validatePermissionInput(model.PermissionTypeOp, 11, code, "名称", "", ""); err == nil {
			t.Fatalf("非法权限标识 %q 应报错", code)
		}
	}
	// 未知类型应报错
	if _, err := validatePermissionInput(9, 0, "x:y", "名称", "", ""); err == nil {
		t.Fatal("未知节点类型应报错")
	}
}

// TestResolvePermissionStatus 测试状态解析：不传保持原值，合法值生效，非法值报错。
func TestResolvePermissionStatus(t *testing.T) {
	enabled := model.PermissionStatusEnabled
	disabled := model.PermissionStatusDisabled
	invalid := int8(9)

	if got, err := resolvePermissionStatus(nil, enabled); err != nil || got != enabled {
		t.Fatalf("不传状态应保持原值，got=%d err=%v", got, err)
	}
	if got, err := resolvePermissionStatus(&disabled, enabled); err != nil || got != disabled {
		t.Fatalf("显式传入停用应生效，got=%d err=%v", got, err)
	}
	if _, err := resolvePermissionStatus(&invalid, enabled); err == nil {
		t.Fatal("非法状态应报错")
	}
}
