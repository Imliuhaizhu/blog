package profile

import (
	api "blog/api/profile"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	"blog/dao/rbac"
	"blog/helper"
	"encoding/json"
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GetProfile 返回站点管理员（内置 admin 角色）的完整个人资料和站点统计，供首页个人卡片展示。
// 请求示例：GET /get_profile（无需登录）
func (frontHandler) GetProfile(c *gin.Context) {
	resp := &api.FrontProfileResp{
		SocialAccounts: make([]api.ProfileSocialAccount, 0),
		TechFields:     make([]string, 0),
		Hobbies:        make([]string, 0),
	}

	if err := dao.Db.Model(&model.Article{}).
		Where("status = ?", model.ArticleStatusPublished).
		Count(&resp.Stats.ArticleCount).Error; err != nil {
		helper.Error(c, 1, "获取站点统计失败")
		return
	}
	if err := dao.Db.Model(&model.Tag{}).Count(&resp.Stats.TagCount).Error; err != nil {
		helper.Error(c, 1, "获取站点统计失败")
		return
	}

	var adminRole model.Role
	err := dao.Db.Select("id").
		Where("code = ? AND status = ?", model.AdminRoleCode, model.RoleStatusEnabled).
		First(&adminRole).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		helper.Success(c, resp, "获取个人信息成功")
		return
	}
	if err != nil {
		helper.Error(c, 1, "获取个人信息失败")
		return
	}

	var row struct {
		UserID         int64  `gorm:"column:user_id"`
		Nickname       string `gorm:"column:nickname"`
		Avatar         string `gorm:"column:avatar"`
		Signature      string `gorm:"column:signature"`
		Address        string `gorm:"column:address"`
		Education      string `gorm:"column:education"`
		WorkExperience string `gorm:"column:work_experience"`
		SocialAccounts string `gorm:"column:social_accounts"`
		TechFields     string `gorm:"column:tech_fields"`
		Hobbies        string `gorm:"column:hobbies"`
	}
	err = dao.Db.Table(model.TableNameUser+" AS u").
		Select("u.id AS user_id, u.nickname, COALESCE(u.avatar, '') AS avatar, COALESCE(u.signature, '') AS signature, "+
			"COALESCE(u.address, '') AS address, COALESCE(u.education, '') AS education, "+
			"COALESCE(u.work_experience, '') AS work_experience, COALESCE(u.social_accounts, '') AS social_accounts, "+
			"COALESCE(u.tech_fields, '') AS tech_fields, COALESCE(u.hobbies, '') AS hobbies").
		Joins("JOIN user_role AS ur ON ur.user_id = u.id").
		Where("ur.role_id = ?", adminRole.ID).
		Order("u.id asc").
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		helper.Success(c, resp, "获取个人信息成功")
		return
	}
	if err != nil {
		helper.Error(c, 1, "获取个人信息失败")
		return
	}

	resp.UserID = row.UserID
	resp.Nickname = row.Nickname
	resp.Identities = rbac.LoadDisplayIdentity(row.UserID)
	resp.Avatar = row.Avatar
	resp.Signature = row.Signature
	resp.Address = row.Address
	resp.Education = row.Education
	resp.WorkExperience = row.WorkExperience
	resp.SocialAccounts = decodeProfileSocialAccounts(row.SocialAccounts)
	resp.TechFields = decodeProfileStringList(row.TechFields)
	resp.Hobbies = decodeProfileStringList(row.Hobbies)

	helper.Success(c, resp, "获取个人信息成功")
}

// GetMyProfile 返回当前登录用户自己的昵称、邮箱和头像，供前台顶栏展示。
// 请求示例：GET /get_my_profile（需要登录）
func (frontHandler) GetMyProfile(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, 1, "请先登录")
		return
	}

	var row struct {
		ID       int64  `gorm:"column:id"`
		Nickname string `gorm:"column:nickname"`
		Email    string `gorm:"column:email"`
		Avatar   string `gorm:"column:avatar"`
	}
	if err := dao.Db.Table(model.TableNameUser+" AS u").
		Select("u.id, u.nickname, u.email, COALESCE(u.avatar, '') AS avatar").
		Where("u.id = ?", info.UID).
		Take(&row).Error; err != nil {
		helper.Error(c, 1, "用户不存在")
		return
	}

	email, err := helper.DecryptEmail(row.Email)
	if err != nil {
		helper.Error(c, 1, "获取个人信息失败")
		return
	}

	helper.Success(c, api.MyProfileResp{
		UserID:     row.ID,
		Nickname:   row.Nickname,
		Identities: rbac.LoadDisplayIdentity(row.ID),
		Email:      helper.MaskEmail(email),
		Avatar:     row.Avatar,
	}, "获取个人信息成功")
}

func decodeProfileStringList(raw string) []string {
	list := make([]string, 0)
	if raw == "" {
		return list
	}
	_ = json.Unmarshal([]byte(raw), &list)
	if list == nil {
		list = make([]string, 0)
	}
	return list
}

func decodeProfileSocialAccounts(raw string) []api.ProfileSocialAccount {
	list := make([]api.ProfileSocialAccount, 0)
	if raw == "" {
		return list
	}
	_ = json.Unmarshal([]byte(raw), &list)
	if list == nil {
		list = make([]api.ProfileSocialAccount, 0)
	}
	return list
}
