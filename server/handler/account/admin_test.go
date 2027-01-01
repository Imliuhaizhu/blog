package account

import (
	"blog/dao"
	"blog/dao/model"
	"blog/helper"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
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
