package rbac

import (
	api "blog/api/rbac"
	"blog/dao"
	"blog/dao/model"
	"blog/dao/rbac"
	"blog/helper"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 角色名称、说明的长度上限（按"字符数"而非字节数，中文一个字算一个）
const (
	maxRoleNameRunes        = 64
	maxRoleDescriptionRunes = 255
)

// ListRoles 返回全部角色及用户数、权限数统计：GET /admin/role/list
func (handler) ListRoles(c *gin.Context) {
	// 1. 查全部角色，按 sort、id 排序
	var roles []model.Role
	if err := dao.Db.Order("sort ASC, id ASC").Find(&roles).Error; err != nil {
		helper.Error(c, 1, "获取角色列表失败")
		return
	}

	// 2. 统计每个角色绑定了多少个用户：user_role 关联表按 role_id 分组计数。
	var countRows []struct {
		RoleID    int64
		UserCount int64
	}
	if err := dao.Db.Model(&model.UserRole{}).
		Select("role_id, COUNT(*) AS user_count").
		Group("role_id").
		Scan(&countRows).Error; err != nil {
		helper.Error(c, 1, "获取角色列表失败")
		return
	}
	userCounts := make(map[int64]int64, len(countRows))
	for _, row := range countRows {
		userCounts[row.RoleID] = row.UserCount
	}

	// 3. 把角色模型 + 统计拼成接口响应列表，权限数直接取角色行内 permission_ids 长度。
	list := make([]api.RoleItem, 0, len(roles))
	for _, role := range roles {
		list = append(list, toRoleItem(role, userCounts[role.ID], int64(len(role.PermissionIDList()))))
	}
	helper.Success(c, api.RoleListResp{List: list}, "获取角色列表成功")
}

// toRoleItem 把数据库模型 model.Role 转成接口响应结构 api.RoleItem。
func toRoleItem(role model.Role, userCount, permCount int64) api.RoleItem {
	return api.RoleItem{
		ID:              role.ID,
		Code:            role.Code,
		Name:            role.Name,
		Description:     role.Description,
		Status:          role.Status,
		IsSystem:        role.IsSystem,
		Sort:            role.Sort,
		UserCount:       userCount,
		PermissionCount: permCount,
	}
}

// CreateRole 新建自定义角色，角色编码自动生成 custom_N，可选复制已有角色的权限模板。
// 请求示例：POST /admin/role/create {"name":"评论审核员","description":"审核评论","template_role_id":0}
func (handler) CreateRole(c *gin.Context) {
	// 1. 绑定并校验请求参数
	var req api.RoleCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "角色名称不能为空")
		return
	}
	// 去掉首尾空白后再校验，避免"   "这种纯空格通过必填校验
	name := strings.TrimSpace(req.Name)
	desc := strings.TrimSpace(req.Description)
	if err := validateRoleText(name, desc); err != nil {
		helper.Error(c, 1, err.Error())
		return
	}
	// 2. 角色名称查重
	var sameName int64
	if err := dao.Db.Model(&model.Role{}).Where("name = ?", name).Count(&sameName).Error; err != nil {
		helper.Error(c, 1, "新建角色失败，请稍后重试")
		return
	}
	if sameName > 0 {
		helper.Error(c, 1, "角色名称已存在，请换一个")
		return
	}

	// 3. 如果指定了模板角色，先确认它存在，并取出其中仍启用中的菜单/操作权限
	templatePermIDs := make([]int64, 0)
	if req.TemplateRoleID > 0 {
		var template model.Role
		if err := dao.Db.Select("id, permission_ids").First(&template, req.TemplateRoleID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				helper.Error(c, 1, "模板角色不存在")
				return
			}
			helper.Error(c, 1, "新建角色失败，请稍后重试")
			return
		}
		candidateIDs := template.PermissionIDList()
		if len(candidateIDs) > 0 {
			if err := dao.Db.Model(&model.Permission{}).
				Where("id IN ? AND type IN ? AND status = ?", candidateIDs,
					[]int8{model.PermissionTypeMenu, model.PermissionTypeOp}, model.PermissionStatusEnabled).
				Order("id ASC").
				Pluck("id", &templatePermIDs).Error; err != nil {
				helper.Error(c, 1, "新建角色失败，请稍后重试")
				return
			}
		}
	}

	// 4. 生成角色编码并插入角色行，权限 ID 列表直接写入 permission_ids
	var created model.Role
	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		var codes []string
		if err := tx.Model(&model.Role{}).
			Where("code LIKE ?", model.CustomRolePrefix+"%").
			Pluck("code", &codes).Error; err != nil {
			return err
		}
		role := model.Role{
			Code:          nextCustomCode(codes),
			Name:          name,
			Description:   desc,
			Status:        model.RoleStatusEnabled,
			IsSystem:      model.RoleSystemNo,
			PermissionIDs: model.EncodeInt64JSON(templatePermIDs),
		}
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
		created = role
		return nil
	})
	if err != nil {
		log.Printf("新建角色失败: %v", err)
		helper.Error(c, 1, "新建角色失败，请稍后重试")
		return
	}

	// 5. 角色数据变了，清空所有用户的身份缓存，让权限判断立即生效
	rbac.InvalidateAll()
	// 6. 记录审计日志
	recordAudit(c, "role.create", "role", created.ID, nil, map[string]any{
		"code": created.Code, "name": created.Name, "template_role_id": req.TemplateRoleID,
	})
	// 7. 组装响应返回
	item := toRoleItem(created, 0, int64(len(created.PermissionIDList())))
	helper.Success(c, api.RoleCreateResp{Role: item}, "新建角色成功")
}

// nextCustomCode 根据已有 custom_N 编码生成下一个编码。
func nextCustomCode(codes []string) string {
	max := 0
	for _, code := range codes {
		// 不是 custom_ 前缀的（如内置 admin）直接跳过
		if !strings.HasPrefix(code, model.CustomRolePrefix) {
			continue
		}
		// 去掉前缀取数字部分，Atoi 失败说明编码不规范，忽略
		n, err := strconv.Atoi(strings.TrimPrefix(code, model.CustomRolePrefix))
		if err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("%s%d", model.CustomRolePrefix, max+1)
}

// validateRoleText 校验角色名称与说明：名称必填，两者都有字符数上限。
// 用 utf8.RuneCountInString 按"字符"计数，中文一个字算一个，而不是按字节算。
func validateRoleText(name, desc string) error {
	if name == "" {
		return errors.New("角色名称不能为空")
	}
	if utf8.RuneCountInString(name) > maxRoleNameRunes {
		return fmt.Errorf("角色名称不能超过 %d 个字符", maxRoleNameRunes)
	}
	if utf8.RuneCountInString(desc) > maxRoleDescriptionRunes {
		return fmt.Errorf("角色说明不能超过 %d 个字符", maxRoleDescriptionRunes)
	}
	return nil
}

// UpdateRole 编辑自定义角色的名称、说明与状态；内置角色不可修改。
// 请求示例：PUT /admin/role/update {"id":2,"name":"内容编辑","description":"...","status":1}
func (handler) UpdateRole(c *gin.Context) {
	// 1. 绑定并校验参数
	var req api.RoleUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "角色ID和名称不能为空")
		return
	}
	name := strings.TrimSpace(req.Name)
	desc := strings.TrimSpace(req.Description)
	if err := validateRoleText(name, desc); err != nil {
		helper.Error(c, 1, err.Error())
		return
	}

	// 2. 查角色是否存在
	var role model.Role
	if err := dao.Db.First(&role, req.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "角色不存在")
			return
		}
		helper.Error(c, 1, "修改角色失败，请稍后重试")
		return
	}
	// 3. 内置角色（超级管理员）不允许改名/改说明/停用
	if role.IsSystem == model.RoleSystemYes {
		helper.Error(c, 1, "内置角色不可修改")
		return
	}
	// 4. 查重：名称不能和其他角色（排除自己）重复
	var sameName int64
	if err := dao.Db.Model(&model.Role{}).
		Where("name = ? AND id <> ?", name, role.ID).
		Count(&sameName).Error; err != nil {
		helper.Error(c, 1, "修改角色失败，请稍后重试")
		return
	}
	if sameName > 0 {
		helper.Error(c, 1, "角色名称已存在，请换一个")
		return
	}

	// 5. 处理状态字段：Status 是 *int8 指针，nil 表示前端没传，此时保持原状态不变；
	//    传了则必须是合法值（启用或停用）
	status := role.Status
	if req.Status != nil {
		if *req.Status != model.RoleStatusEnabled && *req.Status != model.RoleStatusDisabled {
			helper.Error(c, 1, "角色状态不合法")
			return
		}
		status = *req.Status
	}
	// 6. 用 map 做更新，只更新指定的列
	updates := map[string]any{"name": name, "description": desc, "status": status}
	if err := dao.Db.Model(&model.Role{}).Where("id = ?", role.ID).Updates(updates).Error; err != nil {
		log.Printf("修改角色失败 role_id=%d: %v", role.ID, err)
		helper.Error(c, 1, "修改角色失败，请稍后重试")
		return
	}
	// 7. 清权限缓存 + 记审计日志（before 是改前的值，after 是改后的值）
	rbac.InvalidateAll()
	recordAudit(c, "role.update", "role", role.ID,
		map[string]any{"name": role.Name, "description": role.Description, "status": role.Status},
		map[string]any{"name": name, "description": desc, "status": status})
	helper.Success(c, api.RoleUpdateResp{}, "修改角色成功")
}

// DeleteRole 删除无用户绑定的自定义角色。
// 请求示例：DELETE /admin/role/:id
func (handler) DeleteRole(c *gin.Context) {
	// 1. 解析路径参数 :id，必须为正整数
	var req api.RoleDeleteReq
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		helper.Error(c, 1, "角色 ID 不合法")
		return
	}
	req.ID = id

	// 2. 查角色是否存在
	var role model.Role
	if err := dao.Db.First(&role, req.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "角色不存在")
			return
		}
		helper.Error(c, 1, "删除角色失败，请稍后重试")
		return
	}
	// 3. 内置角色不可删除
	if role.IsSystem == model.RoleSystemYes {
		helper.Error(c, 1, "内置角色不可删除")
		return
	}
	// 4. 还有用户绑定时不允许删除，提示剩余数量
	var bound int64
	if err := dao.Db.Model(&model.UserRole{}).
		Where("role_id = ?", role.ID).
		Count(&bound).Error; err != nil {
		helper.Error(c, 1, "删除角色失败，请稍后重试")
		return
	}
	if bound > 0 {
		helper.Error(c, 1, fmt.Sprintf("该角色仍有 %d 个用户绑定，请先解除绑定后再删除", bound))
		return
	}

	// 5. 角色权限保存在角色行内，直接删除角色即可
	permIDs := role.PermissionIDList()
	if err := dao.Db.Delete(&model.Role{}, role.ID).Error; err != nil {
		log.Printf("删除角色失败 role_id=%d: %v", role.ID, err)
		helper.Error(c, 1, "删除角色失败，请稍后重试")
		return
	}
	// 6. 清权限缓存 + 记审计日志
	rbac.InvalidateAll()
	recordAudit(c, "role.delete", "role", role.ID, map[string]any{
		"code": role.Code, "name": role.Name, "permission_ids": permIDs,
	}, nil)
	helper.Success(c, api.RoleDeleteResp{}, "删除角色成功")
}

// GetRolePermissions 查询角色已授权的权限节点 ID 列表。
// 请求示例：GET /admin/role/permissions?role_id=2
func (handler) GetRolePermissions(c *gin.Context) {
	// 1. 绑定 query 参数 role_id（binding:"required" 保证非空）
	var req api.RolePermissionsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.Error(c, 1, "角色 ID 不能为空")
		return
	}
	// 2. 确认角色存在，权限 ID 直接取角色行内 JSON 列表
	var role model.Role
	if err := dao.Db.Select("id, permission_ids").First(&role, req.RoleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "角色不存在")
			return
		}
		helper.Error(c, 1, "获取角色权限失败")
		return
	}
	ids := role.PermissionIDList()
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	helper.Success(c, api.RolePermissionsResp{RoleID: req.RoleID, PermissionIDs: ids}, "获取角色权限成功")
}

// SaveRolePermissions 覆盖式保存角色权限配置；内置超级管理员权限不可修改。
// 请求示例：PUT /admin/role/permissions {"role_id":2,"permission_ids":[11,101,102]}
func (handler) SaveRolePermissions(c *gin.Context) {
	// 1. 绑定参数
	var req api.RoleSavePermissionsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "角色 ID 不能为空")
		return
	}

	// 2. 确认角色存在且不是内置角色（内置角色权限不能改）
	var role model.Role
	if err := dao.Db.First(&role, req.RoleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "角色不存在")
			return
		}
		helper.Error(c, 1, "保存权限失败，请稍后重试")
		return
	}
	if role.IsSystem == model.RoleSystemYes {
		helper.Error(c, 1, "内置角色权限不可修改")
		return
	}

	// 3. 取出全量启用中的权限节点，用于校验前端传来的 ID 是否合法
	var all []model.Permission
	if err := dao.Db.Select("id, parent_id, type").Where("status = ?", model.PermissionStatusEnabled).Find(&all).Error; err != nil {
		helper.Error(c, 1, "保存权限失败，请稍后重试")
		return
	}
	// 4. 校验并规范化勾选结果：过滤目录节点、给操作节点自动补上所属菜单
	finalIDs, err := resolveGrantablePermissionIDs(all, req.PermissionIDs)
	if err != nil {
		helper.Error(c, 1, err.Error())
		return
	}

	// 5. 记录保存前的权限 ID 列表，用于审计日志的 before 快照
	beforeIDs := role.PermissionIDList()
	sort.Slice(beforeIDs, func(i, j int) bool { return beforeIDs[i] < beforeIDs[j] })

	// 6. 覆盖式保存：直接更新角色行的 permission_ids JSON
	if err := dao.Db.Model(&model.Role{}).
		Where("id = ?", role.ID).
		UpdateColumn("permission_ids", model.EncodeInt64JSON(finalIDs)).Error; err != nil {
		log.Printf("保存角色权限失败 role_id=%d: %v", role.ID, err)
		helper.Error(c, 1, "保存权限失败，请稍后重试")
		return
	}

	// 7. 清权限缓存（所有用户都可能受影响）+ 记审计日志
	rbac.InvalidateAll()
	recordAudit(c, "role.save_permissions", "role", role.ID,
		map[string]any{"permission_ids": beforeIDs},
		map[string]any{"permission_ids": finalIDs})
	helper.Success(c, api.RoleSavePermissionsResp{}, "保存权限成功")
}

// resolveGrantablePermissionIDs 校验并规范化勾选的权限节点：
// 忽略目录节点；包含操作节点时自动补齐所属菜单；目录等不可授权节点不写入关系表。
// 返回去重、升序排列后的权限 ID 列表；遇到不存在/已停用的 ID 返回错误。
func resolveGrantablePermissionIDs(all []model.Permission, requested []int64) ([]int64, error) {
	// 建一个 ID -> 权限 的索引，方便后面 O(1) 查找
	byID := make(map[int64]model.Permission, len(all))
	for _, p := range all {
		byID[p.ID] = p
	}
	selected := make(map[int64]struct{}) // 用 map 当集合，天然去重
	for _, id := range requested {
		p, ok := byID[id]
		if !ok {
			return nil, errors.New("包含无效或已停用的权限节点")
		}
		// 目录节点不可授权，直接忽略
		if p.Type == model.PermissionTypeDir {
			continue
		}
		selected[p.ID] = struct{}{}
		// 勾了操作节点，自动把它的父菜单也加上，否则菜单不显示就没有入口
		if p.Type == model.PermissionTypeOp {
			if parent, ok := byID[p.ParentID]; ok && parent.Type == model.PermissionTypeMenu {
				selected[parent.ID] = struct{}{}
			}
		}
	}
	// 把集合转成切片并排序，保证入库顺序和返回稳定
	result := make([]int64, 0, len(selected))
	for id := range selected {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result, nil
}
