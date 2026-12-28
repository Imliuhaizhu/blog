package rbac

import (
	"blog/dao"
	"blog/dao/model"
	"log"
	"strings"
)

// DisplayIdentity 描述用户对外展示的身份标识：
// Custom 为管理员在后台手动覆盖的身份，Default 为跟随最高启用角色得到的默认身份，Final 为最终展示值。
type DisplayIdentity struct {
	Custom  string
	Default string
	Final   string
}

// resolveDisplayIdentity 计算最终身份标识：管理员手动覆盖优先，其次取默认角色身份。
func resolveDisplayIdentity(custom, defaultIdentity string) string {
	custom = strings.TrimSpace(custom)
	if custom != "" {
		return custom
	}
	return strings.TrimSpace(defaultIdentity)
}

// LoadDisplayIdentities 批量计算一批用户对外展示的身份标识，避免列表页逐用户查询。
// 管理员在 user.identity 填写的自定义身份优先；否则取排序最靠前的启用角色名称
// （内置 admin 角色 sort=0 排在最前，默认显示“超级管理员”）；没有任何角色时返回空串。
// 查询失败只记录日志并返回已解析的部分，不阻断主流程。
func LoadDisplayIdentities(uids []int64) map[int64]DisplayIdentity {
	result := make(map[int64]DisplayIdentity, len(uids))
	ids := make([]int64, 0, len(uids))
	seen := make(map[int64]struct{}, len(uids))
	for _, uid := range uids {
		if uid <= 0 {
			continue
		}
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		ids = append(ids, uid)
		result[uid] = DisplayIdentity{}
	}
	if len(ids) == 0 {
		return result
	}

	var userRows []struct {
		ID       int64
		Identity string
		RoleIDs  string
	}
	if err := dao.Db.Model(&model.User{}).
		Select("id, `identity`, role_ids").
		Where("id IN ?", ids).
		Find(&userRows).Error; err != nil {
		log.Printf("查询用户自定义身份标识失败: %v", err)
		return result
	}

	roleIDsByUser := make(map[int64][]int64, len(userRows))
	allRoleIDs := make([]int64, 0)
	roleSeen := make(map[int64]struct{})
	for _, row := range userRows {
		item := result[row.ID]
		item.Custom = strings.TrimSpace(row.Identity)
		result[row.ID] = item
		roleIDs := model.ParseInt64JSON(row.RoleIDs)
		roleIDsByUser[row.ID] = roleIDs
		for _, roleID := range roleIDs {
			if _, ok := roleSeen[roleID]; ok {
				continue
			}
			roleSeen[roleID] = struct{}{}
			allRoleIDs = append(allRoleIDs, roleID)
		}
	}

	if len(allRoleIDs) > 0 {
		var roleRows []struct {
			ID   int64
			Name string
			Sort int32
		}
		if err := dao.Db.Model(&model.Role{}).
			Select("id, name, sort").
			Where("id IN ? AND status = ?", allRoleIDs, model.RoleStatusEnabled).
			Find(&roleRows).Error; err != nil {
			log.Printf("查询用户默认身份角色失败: %v", err)
		} else {
			rolesByID := make(map[int64]struct {
				Name string
				Sort int32
			}, len(roleRows))
			for _, role := range roleRows {
				rolesByID[role.ID] = struct {
					Name string
					Sort int32
				}{Name: role.Name, Sort: role.Sort}
			}
			for uid, roleIDs := range roleIDsByUser {
				var bestName string
				var bestSort int32
				var bestID int64
				found := false
				for _, roleID := range roleIDs {
					role, ok := rolesByID[roleID]
					if !ok {
						continue
					}
					if !found || role.Sort < bestSort || (role.Sort == bestSort && roleID < bestID) {
						bestName = role.Name
						bestSort = role.Sort
						bestID = roleID
						found = true
					}
				}
				if found {
					item := result[uid]
					item.Default = strings.TrimSpace(bestName)
					result[uid] = item
				}
			}
		}
	}

	for uid, item := range result {
		item.Final = resolveDisplayIdentity(item.Custom, item.Default)
		result[uid] = item
	}
	return result
}

// LoadDisplayIdentity 返回单个用户对外展示的身份标识，没有身份时返回空串。
func LoadDisplayIdentity(uid int64) string {
	return LoadDisplayIdentities([]int64{uid})[uid].Final
}
