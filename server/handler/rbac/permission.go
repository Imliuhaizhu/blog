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
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 权限节点各字段的长度上限（按字符数计算，中文一个字算一个）。
const (
	maxPermissionCodeRunes = 64
	maxPermissionNameRunes = 64
	maxPermissionPathRunes = 128
	maxPermissionDescRunes = 255
)

// permissionCodePattern 限制权限标识格式：字母或数字开头，允许字母、数字、冒号、下划线、短横线。
var permissionCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_-]*$`)

// permissionInput 是校验并规范化后的权限节点字段，可直接写入 permission 表。
type permissionInput struct {
	ParentID    int64
	Code        string
	Name        string
	Type        int8
	Path        string
	Description string
}

// ListManagePermissions 返回包含停用节点在内的完整权限树，供权限节点管理页展示。
// 请求示例：GET /admin/permission/list
func (handler) ListManagePermissions(c *gin.Context) {
	var rows []model.Permission
	if err := dao.Db.Model(&model.Permission{}).Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		helper.Error(c, 1, "获取权限节点失败，请稍后重试")
		return
	}
	helper.Success(c, api.PermissionListResp{List: buildPermissionTree(rows)}, "获取权限节点成功")
}

// CreatePermission 新建目录、菜单或操作权限节点；权限标识可与已软删除节点相同，此时恢复旧节点。
// 请求示例：POST /admin/permission/create {"parent_id":11,"code":"music:manage","name":"管理背景音乐","type":3}
func (handler) CreatePermission(c *gin.Context) {
	// 1. 绑定参数并校验状态与节点字段
	var req api.PermissionCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "请填写完整的权限节点信息")
		return
	}
	status, err := resolvePermissionStatus(req.Status, model.PermissionStatusEnabled)
	if err != nil {
		helper.Error(c, 1, err.Error())
		return
	}
	fields, err := validatePermissionInput(req.Type, req.ParentID, req.Code, req.Name, req.Path, req.Description)
	if err != nil {
		helper.Error(c, 1, err.Error())
		return
	}
	if err := ensurePermissionParent(fields.Type, fields.ParentID, status, 0); err != nil {
		helper.Error(c, 1, err.Error())
		return
	}

	// 2. 按权限标识查重；软删除记录允许被重新创建（恢复原记录占用唯一索引）
	created := model.Permission{
		ParentID:    fields.ParentID,
		Code:        fields.Code,
		Name:        fields.Name,
		Type:        fields.Type,
		Path:        fields.Path,
		Sort:        req.Sort,
		Status:      status,
		Description: fields.Description,
	}
	var existing model.Permission
	findErr := dao.Db.Unscoped().Where("code = ?", fields.Code).First(&existing).Error
	switch {
	case findErr == nil && !existing.DeletedAt.Valid:
		helper.Error(c, 1, "权限标识已存在，请更换")
		return
	case findErr == nil && existing.DeletedAt.Valid:
		created.ID = existing.ID
		if err := dao.Db.Unscoped().Model(&model.Permission{}).Where("id = ?", existing.ID).Updates(map[string]any{
			"parent_id":   created.ParentID,
			"code":        created.Code,
			"name":        created.Name,
			"type":        created.Type,
			"path":        created.Path,
			"sort":        created.Sort,
			"status":      created.Status,
			"description": created.Description,
			"deleted_at":  nil,
		}).Error; err != nil {
			log.Printf("恢复已删除权限节点失败 code=%s: %v", created.Code, err)
			helper.Error(c, 1, "新建权限节点失败，请稍后重试")
			return
		}
	case errors.Is(findErr, gorm.ErrRecordNotFound):
		if err := dao.Db.Create(&created).Error; err != nil {
			log.Printf("新建权限节点失败 code=%s: %v", created.Code, err)
			helper.Error(c, 1, "新建权限节点失败，请稍后重试")
			return
		}
	default:
		log.Printf("查询权限标识失败 code=%s: %v", created.Code, findErr)
		helper.Error(c, 1, "新建权限节点失败，请稍后重试")
		return
	}

	// 3. 清权限缓存 + 记审计日志 + 返回节点信息
	rbac.InvalidateAll()
	recordAudit(c, "permission.create", "permission", created.ID, nil, permissionAuditSnapshot(created))
	helper.Success(c, api.PermissionCreateResp{Permission: toPermissionNode(created, nil)}, "新建权限节点成功")
}

// UpdatePermission 编辑权限节点的名称、标识、父节点、路由、排序、状态与说明；
// 节点类型不可修改，停用目录或菜单时会同步停用其下级节点。
// 请求示例：PUT /admin/permission/update {"id":330,"parent_id":11,"code":"music:manage","name":"管理背景音乐","sort":10,"status":0}
func (handler) UpdatePermission(c *gin.Context) {
	// 1. 绑定参数并确认节点存在
	var req api.PermissionUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil || req.ID <= 0 {
		helper.Error(c, 1, "请填写完整的权限节点信息")
		return
	}
	var existing model.Permission
	if err := dao.Db.First(&existing, req.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "权限节点不存在")
			return
		}
		helper.Error(c, 1, "修改权限节点失败，请稍后重试")
		return
	}

	// 2. 校验状态、字段与父节点（类型沿用既有值，防止结构被改乱）
	status, err := resolvePermissionStatus(req.Status, existing.Status)
	if err != nil {
		helper.Error(c, 1, err.Error())
		return
	}
	fields, err := validatePermissionInput(existing.Type, req.ParentID, req.Code, req.Name, req.Path, req.Description)
	if err != nil {
		helper.Error(c, 1, err.Error())
		return
	}
	if err := ensurePermissionParent(existing.Type, fields.ParentID, status, existing.ID); err != nil {
		helper.Error(c, 1, err.Error())
		return
	}

	// 3. 校验权限标识唯一：其他未删除节点占用则报错；只命中已软删除节点则物理清理释放唯一索引
	var conflict model.Permission
	conflictErr := dao.Db.Unscoped().Where("code = ? AND id <> ?", fields.Code, existing.ID).First(&conflict).Error
	switch {
	case conflictErr == nil && !conflict.DeletedAt.Valid:
		helper.Error(c, 1, "权限标识已存在，请更换")
		return
	case conflictErr == nil && conflict.DeletedAt.Valid:
		if err := dao.Db.Unscoped().Delete(&model.Permission{}, conflict.ID).Error; err != nil {
			log.Printf("清理已删除的同名权限节点失败 code=%s: %v", fields.Code, err)
			helper.Error(c, 1, "修改权限节点失败，请稍后重试")
			return
		}
	case errors.Is(conflictErr, gorm.ErrRecordNotFound):
	default:
		log.Printf("校验权限标识唯一失败 code=%s: %v", fields.Code, conflictErr)
		helper.Error(c, 1, "修改权限节点失败，请稍后重试")
		return
	}

	// 4. 事务内更新节点本身，停用目录/菜单时同步停用下级节点
	updates := map[string]any{
		"parent_id":   fields.ParentID,
		"code":        fields.Code,
		"name":        fields.Name,
		"path":        fields.Path,
		"sort":        req.Sort,
		"status":      status,
		"description": fields.Description,
	}
	err = dao.Db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Permission{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
			return err
		}
		if status == model.PermissionStatusDisabled {
			return disablePermissionDescendants(tx, existing)
		}
		return nil
	})
	if err != nil {
		log.Printf("修改权限节点失败 id=%d: %v", existing.ID, err)
		helper.Error(c, 1, "修改权限节点失败，请稍后重试")
		return
	}

	// 5. 清权限缓存 + 记审计日志（before/after 分别记录修改前后的字段）
	updated := existing
	updated.ParentID = fields.ParentID
	updated.Code = fields.Code
	updated.Name = fields.Name
	updated.Path = fields.Path
	updated.Sort = req.Sort
	updated.Status = status
	updated.Description = fields.Description
	rbac.InvalidateAll()
	recordAudit(c, "permission.update", "permission", existing.ID,
		permissionAuditSnapshot(existing), permissionAuditSnapshot(updated))
	helper.Success(c, api.PermissionUpdateResp{}, "修改权限节点成功")
}

// DeletePermission 删除没有子节点的权限节点，并清理角色授权关联（软删除，重启后不会被种子数据复活）。
// 请求示例：DELETE /admin/permission/330
func (handler) DeletePermission(c *gin.Context) {
	// 1. 解析路径参数并确认节点存在
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		helper.Error(c, 1, "权限节点 ID 不合法")
		return
	}
	var existing model.Permission
	if err := dao.Db.First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "权限节点不存在")
			return
		}
		helper.Error(c, 1, "删除权限节点失败，请稍后重试")
		return
	}

	// 2. 存在子节点的目录/菜单不允许直接删除，必须先处理子节点
	var childCount int64
	if err := dao.Db.Model(&model.Permission{}).Where("parent_id = ?", existing.ID).Count(&childCount).Error; err != nil {
		helper.Error(c, 1, "删除权限节点失败，请稍后重试")
		return
	}
	if childCount > 0 {
		helper.Error(c, 1, fmt.Sprintf("该节点下还有 %d 个子节点，请先删除子节点", childCount))
		return
	}

	// 3. 事务内从包含该权限的角色 permission_ids JSON 中移除它，再软删除权限节点
	var allRoles []model.Role
	if err := dao.Db.Model(&model.Role{}).Select("id, permission_ids").Find(&allRoles).Error; err != nil {
		log.Printf("读取角色权限失败: %v", err)
		helper.Error(c, 1, "删除权限节点失败，请稍后重试")
		return
	}
	roles := make([]model.Role, 0)
	for _, role := range allRoles {
		for _, pid := range role.PermissionIDList() {
			if pid == existing.ID {
				roles = append(roles, role)
				break
			}
		}
	}
	grantedRoles := int64(len(roles))
	err = dao.Db.Transaction(func(tx *gorm.DB) error {
		for _, role := range roles {
			ids := role.PermissionIDList()
			kept := make([]int64, 0, len(ids))
			for _, pid := range ids {
				if pid != existing.ID {
					kept = append(kept, pid)
				}
			}
			if err := tx.Model(&model.Role{}).
				Where("id = ?", role.ID).
				UpdateColumn("permission_ids", model.EncodeInt64JSON(kept)).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&model.Permission{}, existing.ID).Error
	})
	if err != nil {
		log.Printf("删除权限节点失败 id=%d: %v", existing.ID, err)
		helper.Error(c, 1, "删除权限节点失败，请稍后重试")
		return
	}

	// 4. 清权限缓存 + 记审计日志
	rbac.InvalidateAll()
	before := permissionAuditSnapshot(existing)
	before["revoked_role_count"] = grantedRoles
	recordAudit(c, "permission.delete", "permission", existing.ID, before, nil)
	helper.Success(c, api.PermissionDeleteResp{}, "删除权限节点成功")
}

// resolvePermissionStatus 解析状态字段：nil 表示保持当前状态，显式传值必须是启用或停用。
func resolvePermissionStatus(status *int8, current int8) (int8, error) {
	if status == nil {
		return current, nil
	}
	if *status != model.PermissionStatusEnabled && *status != model.PermissionStatusDisabled {
		return current, errors.New("权限节点状态不合法")
	}
	return *status, nil
}

// validatePermissionInput 校验并规范化权限节点的文本字段与父子类型约束：
// 目录不允许设置父节点和路由；菜单必须挂在目录下并填写以 / 开头的路由；操作必须挂在菜单下且不保留路由。
func validatePermissionInput(typ int8, parentID int64, code, name, path, desc string) (permissionInput, error) {
	if typ != model.PermissionTypeDir && typ != model.PermissionTypeMenu && typ != model.PermissionTypeOp {
		return permissionInput{}, errors.New("权限节点类型不合法")
	}
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	path = strings.TrimSpace(path)
	desc = strings.TrimSpace(desc)

	if code == "" {
		return permissionInput{}, errors.New("权限标识不能为空")
	}
	if utf8.RuneCountInString(code) > maxPermissionCodeRunes {
		return permissionInput{}, fmt.Errorf("权限标识不能超过 %d 个字符", maxPermissionCodeRunes)
	}
	if !permissionCodePattern.MatchString(code) {
		return permissionInput{}, errors.New("权限标识只能包含字母、数字、冒号、下划线和短横线，且需以字母或数字开头")
	}
	if name == "" {
		return permissionInput{}, errors.New("权限名称不能为空")
	}
	if utf8.RuneCountInString(name) > maxPermissionNameRunes {
		return permissionInput{}, fmt.Errorf("权限名称不能超过 %d 个字符", maxPermissionNameRunes)
	}
	if utf8.RuneCountInString(desc) > maxPermissionDescRunes {
		return permissionInput{}, fmt.Errorf("权限说明不能超过 %d 个字符", maxPermissionDescRunes)
	}

	if typ == model.PermissionTypeDir {
		if parentID != 0 {
			return permissionInput{}, errors.New("目录节点不能指定父节点")
		}
		path = ""
	}
	if typ == model.PermissionTypeMenu {
		if parentID <= 0 {
			return permissionInput{}, errors.New("请选择所属目录")
		}
		if path == "" {
			return permissionInput{}, errors.New("菜单节点必须填写前端路由路径")
		}
		if !strings.HasPrefix(path, "/") {
			return permissionInput{}, errors.New("前端路由路径需以 / 开头")
		}
		if utf8.RuneCountInString(path) > maxPermissionPathRunes {
			return permissionInput{}, fmt.Errorf("前端路由路径不能超过 %d 个字符", maxPermissionPathRunes)
		}
	}
	if typ == model.PermissionTypeOp {
		if parentID <= 0 {
			return permissionInput{}, errors.New("请选择所属菜单")
		}
		path = ""
	}

	return permissionInput{
		ParentID:    parentID,
		Code:        code,
		Name:        name,
		Type:        typ,
		Path:        path,
		Description: desc,
	}, nil
}

// ensurePermissionParent 校验父节点存在、类型匹配，且启用的子节点不能挂到已停用的父节点下。
func ensurePermissionParent(typ int8, parentID int64, status int8, selfID int64) error {
	if typ == model.PermissionTypeDir {
		return nil
	}
	if parentID == selfID {
		return errors.New("父节点不能是节点自身")
	}
	var parent model.Permission
	if err := dao.Db.Select("id, type, status").First(&parent, parentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("父节点不存在")
		}
		log.Printf("查询父权限节点失败 parent_id=%d: %v", parentID, err)
		return errors.New("校验父节点失败，请稍后重试")
	}
	if typ == model.PermissionTypeMenu && parent.Type != model.PermissionTypeDir {
		return errors.New("菜单节点必须挂在目录下")
	}
	if typ == model.PermissionTypeOp && parent.Type != model.PermissionTypeMenu {
		return errors.New("操作节点必须挂在菜单下")
	}
	if status == model.PermissionStatusEnabled && parent.Status != model.PermissionStatusEnabled {
		return errors.New("父节点已停用，请先启用父节点")
	}
	return nil
}

// disablePermissionDescendants 在事务内同步停用指定目录或菜单下的所有下级节点。
func disablePermissionDescendants(tx *gorm.DB, perm model.Permission) error {
	switch perm.Type {
	case model.PermissionTypeDir:
		var menuIDs []int64
		if err := tx.Model(&model.Permission{}).
			Where("parent_id = ? AND type = ?", perm.ID, model.PermissionTypeMenu).
			Pluck("id", &menuIDs).Error; err != nil {
			return err
		}
		if len(menuIDs) == 0 {
			return nil
		}
		if err := tx.Model(&model.Permission{}).
			Where("id IN ?", menuIDs).
			Update("status", model.PermissionStatusDisabled).Error; err != nil {
			return err
		}
		return tx.Model(&model.Permission{}).
			Where("parent_id IN ? AND type = ?", menuIDs, model.PermissionTypeOp).
			Update("status", model.PermissionStatusDisabled).Error
	case model.PermissionTypeMenu:
		return tx.Model(&model.Permission{}).
			Where("parent_id = ? AND type = ?", perm.ID, model.PermissionTypeOp).
			Update("status", model.PermissionStatusDisabled).Error
	default:
		return nil
	}
}

// permissionAuditSnapshot 把权限节点转换成审计日志里的字段快照。
func permissionAuditSnapshot(p model.Permission) map[string]any {
	return map[string]any{
		"code":        p.Code,
		"name":        p.Name,
		"type":        p.Type,
		"parent_id":   p.ParentID,
		"path":        p.Path,
		"sort":        p.Sort,
		"status":      p.Status,
		"description": p.Description,
	}
}
