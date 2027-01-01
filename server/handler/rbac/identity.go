package rbac

import (
	api "blog/api/rbac"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	rbac "blog/dao/rbac"
	"blog/helper"
	"log"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// normalizedIdentity 是校验通过、待写入 user_identity 的一条展示身份。
type normalizedIdentity struct {
	RoleID   *int64
	Identity *string
	Name     string
}

// roleNameMap 把启用角色列表转换为 角色ID -> 角色名称 映射。
func roleNameMap(display rbac.DisplayIdentity) map[int64]string {
	roles := make(map[int64]string, len(display.Default))
	for _, item := range display.Default {
		if item.RoleID > 0 {
			roles[item.RoleID] = item.Name
		}
	}
	return roles
}

// customIdentitySet 返回用户当前已有的自定义头衔集合（用于本人自选时校验只能沿用已有头衔）。
func customIdentitySet(display rbac.DisplayIdentity) map[string]struct{} {
	set := make(map[string]struct{})
	for _, item := range display.Selected {
		if item.RoleID == 0 {
			if name := strings.TrimSpace(item.Name); name != "" {
				set[name] = struct{}{}
			}
		}
	}
	return set
}

// identityItemsOf 把 dao 层的展示身份条目转换为 API 条目，保证 JSON 是 [] 而不是 null。
func identityItemsOf(list []rbac.DisplayIdentityItem) []api.UserIdentityItem {
	items := make([]api.UserIdentityItem, 0, len(list))
	for _, item := range list {
		items = append(items, api.UserIdentityItem{RoleID: item.RoleID, Name: item.Name})
	}
	return items
}

// buildIdentitySelections 校验并规范化待保存的展示身份列表，返回面向用户的错误文案（为空表示通过）。
// ownedRoles 是该用户拥有的启用角色；existingCustom 是其已有自定义头衔；
// allowNewCustom 为 true 表示允许新增自定义头衔（管理员），否则自定义头衔只能沿用已有的（本人自选）。
func buildIdentitySelections(items []api.UserIdentityItem, ownedRoles map[int64]string, existingCustom map[string]struct{}, allowNewCustom bool) ([]normalizedIdentity, string) {
	if len(items) > rbac.MaxDisplayIdentities {
		return nil, "最多选择 3 个身份标识"
	}
	result := make([]normalizedIdentity, 0, len(items))
	seenNames := make(map[string]struct{}, len(items))
	seenRoles := make(map[int64]struct{}, len(items))
	for _, item := range items {
		if item.RoleID > 0 {
			name, ok := ownedRoles[item.RoleID]
			if !ok {
				return nil, "只能选择该用户拥有的启用角色作为身份标识"
			}
			if _, dup := seenRoles[item.RoleID]; dup {
				return nil, "身份标识不能重复"
			}
			if _, dup := seenNames[name]; dup {
				return nil, "身份标识不能重复"
			}
			seenRoles[item.RoleID] = struct{}{}
			seenNames[name] = struct{}{}
			roleID := item.RoleID
			result = append(result, normalizedIdentity{RoleID: &roleID, Name: name})
			continue
		}
		name, msg := validateUserIdentity(item.Name)
		if msg != "" {
			return nil, msg
		}
		if name == "" {
			return nil, "自定义身份标识不能为空"
		}
		if !allowNewCustom {
			if _, ok := existingCustom[name]; !ok {
				return nil, "自定义身份标识需由管理员设置"
			}
		}
		if _, dup := seenNames[name]; dup {
			return nil, "身份标识不能重复"
		}
		seenNames[name] = struct{}{}
		title := name
		result = append(result, normalizedIdentity{Identity: &title, Name: name})
	}
	return result, ""
}

// saveDisplayIdentities 在给定事务内覆盖保存用户的展示身份列表。
func saveDisplayIdentities(tx *gorm.DB, userID int64, items []normalizedIdentity) error {
	if err := tx.Where("user_id = ?", userID).Delete(&model.UserIdentity{}).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	rows := make([]model.UserIdentity, 0, len(items))
	for i, item := range items {
		rows = append(rows, model.UserIdentity{
			UserID:   userID,
			RoleID:   item.RoleID,
			Identity: item.Identity,
			Sort:     int32(i + 1),
		})
	}
	return tx.Create(&rows).Error
}

// GetMyIdentities 返回当前登录用户当前展示身份、可选角色与已选配置，供个人设置页选择展示身份。
// 请求示例：GET /user/identities（需要登录）
func (handler) GetMyIdentities(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, 1, "请先登录")
		return
	}
	display := rbac.LoadDisplayIdentities([]int64{info.UID})[info.UID]
	available := make([]api.UserIdentityItem, 0, len(display.Default))
	for _, item := range display.Default {
		if item.RoleID > 0 {
			available = append(available, api.UserIdentityItem{RoleID: item.RoleID, Name: item.Name})
		}
	}
	helper.Success(c, api.GetMyIdentitiesResp{
		Identities:        display.Final,
		DefaultIdentities: display.DefaultNames(),
		Selected:          identityItemsOf(display.Selected),
		AvailableRoles:    available,
	}, "获取身份标识成功")
}

// UpdateMyIdentities 修改当前登录用户自己的展示身份列表：
// 只能从本人拥有的启用角色中选择，或保留/移除管理员已设置的自定义头衔，按顺序最多 3 个，空数组恢复默认角色身份。
// 请求示例：PUT /user/identities {"identities":[{"role_id":12},{"role_id":9}]}
func (handler) UpdateMyIdentities(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, 1, "请先登录")
		return
	}
	var req api.UpdateMyIdentitiesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "参数格式不正确")
		return
	}
	before := rbac.LoadDisplayIdentities([]int64{info.UID})[info.UID]
	items, msg := buildIdentitySelections(req.Identities, roleNameMap(before), customIdentitySet(before), false)
	if msg != "" {
		helper.Error(c, 1, msg)
		return
	}
	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		return saveDisplayIdentities(tx, info.UID, items)
	})
	if err != nil {
		log.Printf("保存本人展示身份失败 user_id=%d: %v", info.UID, err)
		helper.Error(c, 1, "保存身份标识失败，请稍后重试")
		return
	}
	after := rbac.LoadDisplayIdentity(info.UID)
	recordAudit(c, "user.update_own_identity", "user", info.UID,
		map[string]any{"identities": before.Final},
		map[string]any{"identities": after})
	helper.Success(c, api.UpdateMyIdentitiesResp{Identities: after}, "身份标识已更新")
}
