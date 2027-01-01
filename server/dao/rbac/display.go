package rbac

import (
	"blog/dao"
	"blog/dao/model"
	"log"
	"strings"
)

// MaxDisplayIdentities 是对外展示身份标识的最大数量。
const MaxDisplayIdentities = 3

// DisplayIdentityItem 是一条展示身份配置：RoleID 大于 0 表示来源于角色，否则是自定义头衔。
type DisplayIdentityItem struct {
	RoleID int64
	Name   string
}

// DisplayIdentity 描述用户对外展示的身份：
// Selected 为用户显式配置且仍然有效的身份（按 sort 排序，角色来源取当前启用角色名）；
// Default 为该用户全部启用角色（按 role.sort, role.id 排序），用于未选择时回退与本人选择候选；
// Final 为最终对外展示的身份名称列表（最多 MaxDisplayIdentities 个）。
type DisplayIdentity struct {
	Selected []DisplayIdentityItem
	Default  []DisplayIdentityItem
	Final    []string
}

// DefaultNames 返回未显式选择时默认展示的角色名列表（最多 MaxDisplayIdentities 个）。
func (d DisplayIdentity) DefaultNames() []string {
	names := make([]string, 0, MaxDisplayIdentities)
	for _, item := range d.Default {
		if len(names) >= MaxDisplayIdentities {
			break
		}
		if name := strings.TrimSpace(item.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// resolveDisplayIdentities 计算最终展示的身份名列表：
// 用户显式选择的身份非空时按顺序使用，否则回退到默认启用角色列表；去重并截断到 MaxDisplayIdentities 个。
func resolveDisplayIdentities(selected, defaultList []DisplayIdentityItem) []string {
	source := selected
	if len(source) == 0 {
		source = defaultList
	}
	names := make([]string, 0, MaxDisplayIdentities)
	seen := make(map[string]struct{}, MaxDisplayIdentities)
	for _, item := range source {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
		if len(names) >= MaxDisplayIdentities {
			break
		}
	}
	return names
}

// LoadDisplayIdentities 批量计算一批用户对外展示的身份标识，避免列表页逐用户查询。
// 用户在 user_identity 中显式选择的身份优先；未选择时回退为全部启用角色名按 role.sort, role.id 排序取前 3 个；
// 角色来源的身份会过滤已停用或已收回的角色，展示文本取当前角色名。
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
		result[uid] = DisplayIdentity{
			Selected: make([]DisplayIdentityItem, 0),
			Default:  make([]DisplayIdentityItem, 0),
			Final:    make([]string, 0),
		}
	}
	if len(ids) == 0 {
		return result
	}

	// 1. 查询用户显式选择的展示身份配置（角色引用或自定义头衔）
	var identityRows []struct {
		ID       uint64
		UserID   int64
		RoleID   *int64
		Identity *string
		Sort     int32
	}
	if err := dao.Db.Model(&model.UserIdentity{}).
		Select("id, user_id, role_id, `identity`, sort").
		Where("user_id IN ?", ids).
		Order("user_id ASC, sort ASC, id ASC").
		Find(&identityRows).Error; err != nil {
		log.Printf("查询用户展示身份配置失败: %v", err)
		return result
	}

	// 2. 查询用户拥有的启用角色（按角色排序值），用于默认回退展示与角色身份解析
	var roleRows []struct {
		UserID int64
		RoleID int64
		Name   string
	}
	if err := dao.Db.Table(model.TableNameUserRole+" AS ur").
		Select("ur.user_id, r.id AS role_id, r.name").
		Joins("JOIN `role` AS r ON r.id = ur.role_id").
		Where("ur.user_id IN ? AND r.status = ?", ids, model.RoleStatusEnabled).
		Order("ur.user_id ASC, r.sort ASC, r.id ASC").
		Scan(&roleRows).Error; err != nil {
		log.Printf("查询用户启用角色失败: %v", err)
		return result
	}
	roleNameByUser := make(map[int64]map[int64]string, len(ids))
	for _, row := range roleRows {
		name := strings.TrimSpace(row.Name)
		item := result[row.UserID]
		if name == "" {
			continue
		}
		item.Default = append(item.Default, DisplayIdentityItem{RoleID: row.RoleID, Name: name})
		result[row.UserID] = item
		if roleNameByUser[row.UserID] == nil {
			roleNameByUser[row.UserID] = make(map[int64]string)
		}
		roleNameByUser[row.UserID][row.RoleID] = name
	}

	// 3. 组装显式选择列表：角色来源只保留仍然启用且属于该用户的角色，自定义头衔去空白保留
	for _, row := range identityRows {
		item, ok := result[row.UserID]
		if !ok {
			continue
		}
		if row.RoleID != nil {
			name, valid := roleNameByUser[row.UserID][*row.RoleID]
			if !valid {
				continue
			}
			item.Selected = append(item.Selected, DisplayIdentityItem{RoleID: *row.RoleID, Name: name})
		} else if row.Identity != nil {
			name := strings.TrimSpace(*row.Identity)
			if name == "" {
				continue
			}
			item.Selected = append(item.Selected, DisplayIdentityItem{Name: name})
		}
		result[row.UserID] = item
	}

	// 4. 计算最终展示列表：显式选择优先，否则回退默认启用角色
	for uid, item := range result {
		item.Final = resolveDisplayIdentities(item.Selected, item.Default)
		result[uid] = item
	}
	return result
}

// LoadDisplayIdentity 返回单个用户最终对外展示的身份标识列表，没有身份时返回空切片。
func LoadDisplayIdentity(uid int64) []string {
	return LoadDisplayIdentities([]int64{uid})[uid].Final
}
