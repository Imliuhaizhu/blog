package account

import (
	"blog/dao"
	"blog/dao/model"
	"blog/handler/chat"
	"blog/helper"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

const defaultSuperAdminNickname = "超级管理员"

// passwordDigest 计算明文密码的 SHA-256 十六进制摘要，与前端 passwordDigest.js 的提交格式保持一致。
func passwordDigest(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

// CreateSuperAdmin 创建一个新的超级管理员账号，并初始化账号安全状态、绑定内置 admin 角色。
// 邮箱、密码规则与前台注册一致：邮箱不能重复，密码长度 6~64 个字符；昵称为空时使用“超级管理员”。
func CreateSuperAdmin(email, password, nickname string) (model.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !isValidEmail(email) {
		return model.User{}, errors.New("请输入正确的邮箱地址")
	}
	if utf8.RuneCountInString(password) < 6 {
		return model.User{}, errors.New("密码长度不能少于 6 位")
	}
	if utf8.RuneCountInString(password) > 64 {
		return model.User{}, errors.New("密码长度不能超过 64 个字符")
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		nickname = defaultSuperAdminNickname
	}
	if utf8.RuneCountInString(nickname) > maxNicknameLength {
		return model.User{}, fmt.Errorf("昵称不能超过 %d 个字", maxNicknameLength)
	}

	emailHash := helper.HashEmail(email)
	var bound int64
	if err := dao.Db.Model(&model.User{}).Where("email_hash = ?", emailHash).Count(&bound).Error; err != nil {
		return model.User{}, errors.New("检查邮箱是否已注册失败，请稍后重试")
	}
	if bound > 0 {
		return model.User{}, errors.New("该邮箱已注册，如需设为超级管理员请在后台用户管理中分配角色")
	}

	var adminRole model.Role
	if err := dao.Db.Select("id").
		Where("code = ? AND status = ?", model.AdminRoleCode, model.RoleStatusEnabled).
		First(&adminRole).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.User{}, errors.New("内置 admin 角色不存在，请先执行 http 或 import 完成数据库初始化")
		}
		return model.User{}, errors.New("查询超级管理员角色失败，请稍后重试")
	}

	hash, err := helper.HashPassword(passwordDigest(password))
	if err != nil {
		return model.User{}, errors.New("生成密码哈希失败，请稍后重试")
	}
	encryptedEmail, err := helper.EncryptEmail(email)
	if err != nil {
		return model.User{}, fmt.Errorf("加密邮箱失败：%w", err)
	}
	accountID, err := generateUniqueAccountID()
	if err != nil {
		return model.User{}, err
	}

	user := model.User{
		ID:           accountID,
		Nickname:     nickname,
		Email:        encryptedEmail,
		EmailHash:    emailHash,
		PasswordHash: hash,
	}
	if err := dao.Db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.UserAuthState{UserID: accountID}).Error; err != nil {
			return err
		}
		return tx.Create(&model.UserRole{UserID: accountID, RoleID: adminRole.ID}).Error
	}); err != nil {
		return model.User{}, errors.New("创建超级管理员失败，请稍后重试")
	}

	uid := user.ID
	chat.RecordAudit(0, "create_super_admin", "user", &uid, map[string]any{
		"account": maskAccount(email),
		"source":  "cli",
	}, "")
	return user, nil
}

func generateUniqueAccountID() (int64, error) {
	for i := 0; i < 10; i++ {
		id, err := generateAccountID()
		if err != nil {
			return 0, errors.New("生成账号 ID 失败，请稍后重试")
		}
		var count int64
		if err := dao.Db.Model(&model.User{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return 0, errors.New("检查账号 ID 失败，请稍后重试")
		}
		if count == 0 {
			return id, nil
		}
	}
	return 0, errors.New("账号 ID 生成失败，请重试")
}
