package account

import (
	"blog/dao"
	"blog/dao/model"
	"blog/helper"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCreateSuperAdmin(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	t.Setenv("DATA_ENCRYPTION_KEY", key)

	if err := dao.Open(filepath.Join(t.TempDir(), "admin.db")); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer dao.Close()
	if err := dao.Migrate(); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	adminRole := model.Role{
		Code:          model.AdminRoleCode,
		Name:          "超级管理员",
		Status:        model.RoleStatusEnabled,
		IsSystem:      model.RoleSystemYes,
		PermissionIDs: "[]",
	}
	if err := dao.Db.Create(&adminRole).Error; err != nil {
		t.Fatalf("create admin role error = %v", err)
	}

	user, err := CreateSuperAdmin("Admin@Example.com", "admin123", "")
	if err != nil {
		t.Fatalf("CreateSuperAdmin() error = %v", err)
	}
	if user.ID < 1_000_000_000 || user.ID > 9_999_999_999 {
		t.Fatalf("unexpected account ID: %d", user.ID)
	}
	if user.Nickname != defaultSuperAdminNickname {
		t.Fatalf("nickname = %q, want %q", user.Nickname, defaultSuperAdminNickname)
	}
	if user.EmailHash != helper.HashEmail("admin@example.com") {
		t.Fatalf("email hash mismatch")
	}
	plainEmail, err := helper.DecryptEmail(user.Email)
	if err != nil {
		t.Fatalf("DecryptEmail() error = %v", err)
	}
	if plainEmail != "admin@example.com" {
		t.Fatalf("decrypted email = %q, want admin@example.com", plainEmail)
	}
	sum := sha256.Sum256([]byte("admin123"))
	digest := hex.EncodeToString(sum[:])
	if !helper.VerifyPassword(digest, user.PasswordHash) {
		t.Fatal("stored password hash does not match frontend-style SHA-256 digest")
	}

	var stateCount, roleCount int64
	if err := dao.Db.Model(&model.UserAuthState{}).Where("user_id = ?", user.ID).Count(&stateCount).Error; err != nil {
		t.Fatalf("count auth state error = %v", err)
	}
	if err := dao.Db.Model(&model.UserRole{}).Where("user_id = ? AND role_id = ?", user.ID, adminRole.ID).Count(&roleCount).Error; err != nil {
		t.Fatalf("count user role error = %v", err)
	}
	if stateCount != 1 || roleCount != 1 {
		t.Fatalf("auth state count = %d, role count = %d, want 1/1", stateCount, roleCount)
	}

	if _, err := CreateSuperAdmin("admin@example.com", "another123", "重复邮箱"); err == nil {
		t.Fatal("creating admin with duplicate email should fail")
	}
	if _, err := CreateSuperAdmin("not-an-email", "admin123", ""); err == nil {
		t.Fatal("creating admin with invalid email should fail")
	}
	if _, err := CreateSuperAdmin("other@example.com", "123", ""); err == nil {
		t.Fatal("creating admin with short password should fail")
	}
}

func TestCreateBackendUserWithRoles(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	t.Setenv("DATA_ENCRYPTION_KEY", key)

	if err := dao.Open(filepath.Join(t.TempDir(), "backend_user.db")); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer dao.Close()
	if err := dao.Migrate(); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	roles := []model.Role{
		{Code: model.AdminRoleCode, Name: "超级管理员", Status: model.RoleStatusEnabled, IsSystem: model.RoleSystemYes, PermissionIDs: "[]"},
		{Code: "custom_1", Name: "评论审核员", Status: model.RoleStatusEnabled, PermissionIDs: "[11,202]"},
		{Code: "custom_2", Name: "文章写手", Status: model.RoleStatusEnabled, PermissionIDs: "[11,102]"},
		{Code: "custom_3", Name: "停用角色", Status: model.RoleStatusDisabled, PermissionIDs: "[]"},
	}
	if err := dao.Db.Create(&roles).Error; err != nil {
		t.Fatalf("create roles error = %v", err)
	}
	// Status 带 default:1 标签，零值会被 GORM 忽略，因此停用状态需显式更新。
	if err := dao.Db.Model(&model.Role{}).Where("id = ?", roles[3].ID).Update("status", model.RoleStatusDisabled).Error; err != nil {
		t.Fatalf("disable role error = %v", err)
	}
	adminRole, reviewerRole, writerRole, disabledRole := roles[0], roles[1], roles[2], roles[3]

	// 只指定一个自定义角色：不应绑定 admin，昵称默认“后台用户”。
	user, assigned, err := CreateBackendUser("Reviewer@Example.com", "secret123", "", []string{"custom_1"})
	if err != nil {
		t.Fatalf("CreateBackendUser(custom_1) error = %v", err)
	}
	if len(assigned) != 1 || assigned[0].Code != "custom_1" {
		t.Fatalf("assigned roles = %+v, want custom_1 only", assigned)
	}
	if user.Nickname != defaultBackendUserNickname {
		t.Fatalf("nickname = %q, want %q", user.Nickname, defaultBackendUserNickname)
	}
	var links []model.UserRole
	if err := dao.Db.Where("user_id = ?", user.ID).Find(&links).Error; err != nil {
		t.Fatalf("query user roles error = %v", err)
	}
	if len(links) != 1 || links[0].RoleID != reviewerRole.ID || links[0].RoleID == adminRole.ID {
		t.Fatalf("user roles = %+v, want only role %d", links, reviewerRole.ID)
	}

	// 按角色名称选择多个角色并去重，保留首次出现顺序。
	user2, assigned, err := CreateBackendUser("writer@example.com", "secret123", "小编", []string{"文章写手", "custom_1", "评论审核员"})
	if err != nil {
		t.Fatalf("CreateBackendUser(multi roles) error = %v", err)
	}
	if len(assigned) != 2 || assigned[0].ID != writerRole.ID || assigned[1].ID != reviewerRole.ID {
		t.Fatalf("assigned roles = %+v, want [writer reviewer]", assigned)
	}
	var links2 []model.UserRole
	if err := dao.Db.Where("user_id = ?", user2.ID).Order("role_id ASC").Find(&links2).Error; err != nil {
		t.Fatalf("query multi user roles error = %v", err)
	}
	if len(links2) != 2 {
		t.Fatalf("user2 role count = %d, want 2", len(links2))
	}

	// 支持按数字角色 ID 指定。
	if _, assigned, err = CreateBackendUser("byid@example.com", "secret123", "按ID", []string{strconv.FormatInt(writerRole.ID, 10)}); err != nil {
		t.Fatalf("CreateBackendUser(role id) error = %v", err)
	} else if len(assigned) != 1 || assigned[0].ID != writerRole.ID {
		t.Fatalf("assigned by id = %+v, want writer role", assigned)
	}

	// 不传角色时保持原有行为：默认超级管理员。
	if _, assigned, err = CreateBackendUser("default-admin@example.com", "secret123", "", nil); err != nil {
		t.Fatalf("CreateBackendUser(default) error = %v", err)
	} else if len(assigned) != 1 || assigned[0].ID != adminRole.ID {
		t.Fatalf("default assigned roles = %+v, want admin", assigned)
	}

	if _, _, err := CreateBackendUser("missing@example.com", "secret123", "", []string{"不存在的角色"}); err == nil {
		t.Fatal("unknown role should fail")
	}
	if _, _, err := CreateBackendUser("disabled@example.com", "secret123", "", []string{disabledRole.Code}); err == nil {
		t.Fatal("disabled role should fail")
	}
	if _, _, err := CreateBackendUser("reviewer@example.com", "secret123", "", []string{"custom_1"}); err == nil {
		t.Fatal("duplicate email should fail")
	}
}
