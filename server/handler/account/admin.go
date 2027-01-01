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
	"strconv"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

const (
	defaultSuperAdminNickname  = "超级管理员"
	defaultBackendUserNickname = "后台用户"
)

// passwordDigest 计算明文密码的 SHA-256 十六进制摘要，与前端 passwordDigest.js 的提交格式保持一致。
func passwordDigest(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

// CreateSuperAdmin 创建一个新的超级管理员账号，并初始化账号安全状态、绑定内置 admin 角色。
func CreateSuperAdmin(email, password, nickname string) (model.User, error) {
	user, _, err := CreateBackendUser(email, password, nickname, nil)
	return user, err
}

// CreateBackendUser 创建后台用户并绑定指定角色。
// roleSelectors 为空时默认绑定内置 admin 角色（超级管理员）；否则按角色编码、角色名称或数字 ID 匹配已启用角色。
// 邮箱、密码规则与前台注册一致：邮箱不能重复，密码长度 6~64 个字符；昵称为空时管理员默认“超级管理员”，其他角色默认“后台用户”。
func CreateBackendUser(email, password, nickname string, roleSelectors []string) (model.User, []model.Role, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !isValidEmail(email) {
		return model.User{}, nil, errors.New("请输入正确的邮箱地址")
	}
	if utf8.RuneCountInString(password) < 6 {
		return model.User{}, nil, errors.New("密码长度不能少于 6 位")
	}
	if utf8.RuneCountInString(password) > 64 {
		return model.User{}, nil, errors.New("密码长度不能超过 64 个字符")
	}
	nickname = strings.TrimSpace(nickname)
	if utf8.RuneCountInString(nickname) > maxNicknameLength {
		return model.User{}, nil, fmt.Errorf("昵称不能超过 %d 个字", maxNicknameLength)
	}

	roles, err := resolveBackendRoles(roleSelectors)
	if err != nil {
		return model.User{}, nil, err
	}
	isSuperAdmin := false
	roleNames := make([]string, 0, len(roles))
	roleCodes := make([]string, 0, len(roles))
	for _, role := range roles {
		if role.Code == model.AdminRoleCode {
			isSuperAdmin = true
		}
		roleNames = append(roleNames, role.Name)
		roleCodes = append(roleCodes, role.Code)
	}
	if nickname == "" {
		if isSuperAdmin {
			nickname = defaultSuperAdminNickname
		} else {
			nickname = defaultBackendUserNickname
		}
	}

	emailHash := helper.HashEmail(email)
	var bound int64
	if err := dao.Db.Model(&model.User{}).Where("email_hash = ?", emailHash).Count(&bound).Error; err != nil {
		return model.User{}, nil, errors.New("检查邮箱是否已注册失败，请稍后重试")
	}
	if bound > 0 {
		return model.User{}, nil, errors.New("该邮箱已注册，请直接在后台用户管理中为该账号分配角色")
	}

	hash, err := helper.HashPassword(passwordDigest(password))
	if err != nil {
		return model.User{}, nil, errors.New("生成密码哈希失败，请稍后重试")
	}
	encryptedEmail, err := helper.EncryptEmail(email)
	if err != nil {
		return model.User{}, nil, fmt.Errorf("加密邮箱失败：%w", err)
	}
	accountID, err := generateUniqueAccountID()
	if err != nil {
		return model.User{}, nil, err
	}

	user := model.User{
		ID:           accountID,
		Nickname:     nickname,
		Email:        encryptedEmail,
		EmailHash:    emailHash,
		PasswordHash: hash,
	}
	userRoles := make([]model.UserRole, 0, len(roles))
	for _, role := range roles {
		userRoles = append(userRoles, model.UserRole{UserID: accountID, RoleID: role.ID})
	}
	if err := dao.Db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.UserAuthState{UserID: accountID}).Error; err != nil {
			return err
		}
		return tx.Create(&userRoles).Error
	}); err != nil {
		return model.User{}, nil, errors.New("创建后台用户失败，请稍后重试")
	}

	uid := user.ID
	chat.RecordAudit(0, "create_backend_user", "user", &uid, map[string]any{
		"account": maskAccount(email),
		"source":  "cli",
		"roles":   strings.Join(roleCodes, ","),
	}, "")
	return user, roles, nil
}

// resolveBackendRoles 将命令行传入的角色标识解析为启用中的角色列表；为空时返回内置 admin 角色。
func resolveBackendRoles(selectors []string) ([]model.Role, error) {
	cleaned := make([]string, 0, len(selectors))
	for _, selector := range selectors {
		if value := strings.TrimSpace(selector); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	if len(cleaned) == 0 {
		var adminRole model.Role
		if err := dao.Db.Select("id, code, name, status").
			Where("code = ? AND status = ?", model.AdminRoleCode, model.RoleStatusEnabled).
			First(&adminRole).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New("内置 admin 角色不存在，请先执行 http 或 import 完成数据库初始化")
			}
			return nil, errors.New("查询超级管理员角色失败，请稍后重试")
		}
		return []model.Role{adminRole}, nil
	}

	var allRoles []model.Role
	if err := dao.Db.Select("id, code, name, status, sort").Order("sort ASC, id ASC").Find(&allRoles).Error; err != nil {
		return nil, errors.New("查询角色列表失败，请稍后重试")
	}
	result := make([]model.Role, 0, len(cleaned))
	seen := make(map[int64]bool, len(cleaned))
	for _, selector := range cleaned {
		matched := make([]model.Role, 0, 1)
		if roleID, err := strconv.ParseInt(selector, 10, 64); err == nil && roleID > 0 {
			for _, role := range allRoles {
				if role.ID == roleID {
					matched = append(matched, role)
					break
				}
			}
		} else {
			for _, role := range allRoles {
				if strings.EqualFold(strings.TrimSpace(role.Code), selector) ||
					strings.EqualFold(strings.TrimSpace(role.Name), selector) {
					matched = append(matched, role)
				}
			}
		}
		if len(matched) == 0 {
			return nil, fmt.Errorf("角色不存在：%s（请使用角色编码或角色名称）", selector)
		}
		if len(matched) > 1 {
			return nil, fmt.Errorf("角色标识不唯一：%s，请改用角色编码指定", selector)
		}
		role := matched[0]
		if role.Status != model.RoleStatusEnabled {
			return nil, fmt.Errorf("角色已停用：%s", selector)
		}
		if !seen[role.ID] {
			seen[role.ID] = true
			result = append(result, role)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("请至少指定一个启用中的角色")
	}
	return result, nil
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
