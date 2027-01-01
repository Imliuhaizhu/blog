package rbac

import (
	"blog/dao"
	"blog/dao/model"
	"blog/dao/rbac"
	"errors"
	"log"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// permSeed 是种子权限节点，对应数据库 permission 表的一行。
// 字段顺序与下面的 permissionSeeds 字面量一致：ID, ParentID, Code, Name, Type, Path, Sort, Description。
type permSeed struct {
	ID          int64  // 固定 ID，方便 ParentID 引用；也保证多次启动幂等
	ParentID    int64  // 父节点 ID，0 表示顶层目录
	Code        string // 权限码，业务里用它判断是否有权限，如 article:create
	Name        string // 展示名称
	Type        int8   // 类型：1=目录 2=菜单 3=操作
	Path        string // 菜单对应的前端路由，操作/目录为空
	Sort        int32  // 同级排序值，越小越靠前
	Description string // 说明文字
}

// 内置超级管理员角色的说明文案
const adminRoleDescription = "内置角色，鉴权直接放行全部接口，不可修改、停用或删除"

// permissionSeeds 是系统内置的权限目录种子数据，分三层：
//   - 目录：ID 1~3，parent_id 为 0
//   - 菜单：ID 11~34，parent_id 指向所属目录
//   - 操作：ID 101~323，parent_id 指向所属菜单（ID 与菜单对应，如 1xx 属于菜单 11）
//
// 编码前缀约定：dir:xxx / menu:xxx / 资源:动作（如 user:list）
var permissionSeeds = []permSeed{
	// 目录
	{1, 0, "dir:content", "内容管理", model.PermissionTypeDir, "", 10, "内容域菜单分组"},
	{2, 0, "dir:community", "社区管理", model.PermissionTypeDir, "", 20, "社区域菜单分组"},
	{3, 0, "dir:system", "系统管理", model.PermissionTypeDir, "", 30, "系统域菜单分组"},
	// 菜单
	{11, 1, "menu:article", "文章管理", model.PermissionTypeMenu, "/admin/articles", 10, "文章管理页面入口"},
	{12, 1, "menu:category", "分类管理", model.PermissionTypeMenu, "/admin/categories", 20, "分类管理页面入口"},
	{13, 1, "menu:tag", "标签管理", model.PermissionTypeMenu, "/admin/tags", 30, "标签管理页面入口"},
	{21, 2, "menu:comment", "评论管理", model.PermissionTypeMenu, "/admin/comments", 10, "评论审核页面入口"},
	{22, 2, "menu:chat", "聊天室管理", model.PermissionTypeMenu, "/admin/chat", 20, "聊天室管理页面入口"},
	{23, 2, "menu:cyberdebate", "赛博斗蛐蛐", model.PermissionTypeMenu, "/admin/cyber-debates", 30, "赛博斗蛐蛐管理页面入口"},
	{31, 3, "menu:user", "用户管理", model.PermissionTypeMenu, "/admin/users", 10, "用户管理页面入口"},
	{32, 3, "menu:role", "角色权限", model.PermissionTypeMenu, "/admin/roles", 20, "角色与权限配置页面入口"},
	{33, 3, "menu:config", "站点配置", model.PermissionTypeMenu, "/admin/config", 30, "站点配置页面入口"},
	{34, 3, "menu:permission", "权限节点", model.PermissionTypeMenu, "/admin/permissions", 25, "权限节点管理页面入口"},
	// 文章操作
	{101, 11, "article:list", "查看文章列表", model.PermissionTypeOp, "", 10, "查看后台文章列表与详情"},
	{102, 11, "article:create", "新建文章", model.PermissionTypeOp, "", 20, "创建新文章"},
	{103, 11, "article:update", "编辑文章", model.PermissionTypeOp, "", 30, "编辑已有文章"},
	{104, 11, "article:delete", "删除文章", model.PermissionTypeOp, "", 40, "删除文章"},
	{105, 11, "article:pin", "置顶文章", model.PermissionTypeOp, "", 50, "设置或取消文章置顶"},
	// 分类操作
	{111, 12, "category:list", "查看分类", model.PermissionTypeOp, "", 10, "查看分类列表"},
	{112, 12, "category:create", "新建分类", model.PermissionTypeOp, "", 20, "创建分类"},
	{113, 12, "category:update", "编辑分类", model.PermissionTypeOp, "", 30, "修改分类"},
	{114, 12, "category:delete", "删除分类", model.PermissionTypeOp, "", 40, "删除分类"},
	// 标签操作
	{121, 13, "tag:list", "查看标签", model.PermissionTypeOp, "", 10, "查看标签列表"},
	{122, 13, "tag:create", "新建标签", model.PermissionTypeOp, "", 20, "创建标签"},
	{123, 13, "tag:update", "编辑标签", model.PermissionTypeOp, "", 30, "修改标签"},
	{124, 13, "tag:delete", "删除标签", model.PermissionTypeOp, "", 40, "删除标签"},
	// 评论操作
	{201, 21, "comment:list", "查看评论", model.PermissionTypeOp, "", 10, "查看评论列表"},
	{202, 21, "comment:approve", "通过评论", model.PermissionTypeOp, "", 20, "审核通过评论"},
	{203, 21, "comment:reject", "驳回评论", model.PermissionTypeOp, "", 30, "驳回评论"},
	{204, 21, "comment:delete", "删除评论", model.PermissionTypeOp, "", 40, "删除评论"},
	// 聊天室操作
	{211, 22, "chat:list", "查看消息", model.PermissionTypeOp, "", 10, "查看聊天室消息与在线用户"},
	{212, 22, "chat:delete-message", "删除消息", model.PermissionTypeOp, "", 20, "删除或屏蔽聊天消息"},
	{213, 22, "chat:mute", "禁言用户", model.PermissionTypeOp, "", 30, "禁言聊天室用户"},
	{214, 22, "chat:ban", "封禁用户", model.PermissionTypeOp, "", 40, "封禁或解封聊天室用户"},
	{215, 22, "chat:handle-report", "处理举报", model.PermissionTypeOp, "", 50, "处理聊天室举报工单"},
	// 赛博斗蛐蛐操作
	{221, 23, "cyberdebate:list", "查看比赛", model.PermissionTypeOp, "", 10, "查看赛博斗蛐蛐比赛"},
	{222, 23, "cyberdebate:stop", "终止比赛", model.PermissionTypeOp, "", 20, "终止进行中的比赛"},
	{223, 23, "cyberdebate:delete", "删除比赛", model.PermissionTypeOp, "", 30, "删除比赛记录"},
	// 用户操作
	{301, 31, "user:list", "查看用户", model.PermissionTypeOp, "", 10, "查看用户列表与详情"},
	{302, 31, "user:create", "新建用户", model.PermissionTypeOp, "", 20, "后台创建用户"},
	{303, 31, "user:update", "编辑用户", model.PermissionTypeOp, "", 30, "编辑用户基础信息"},
	{304, 31, "user:ban", "封禁/解封用户", model.PermissionTypeOp, "", 40, "封禁或解封用户"},
	{305, 31, "user:assign-role", "分配角色", model.PermissionTypeOp, "", 50, "给用户分配或解除角色"},
	{306, 31, "user:mute", "禁言/解除禁言用户", model.PermissionTypeOp, "", 45, "禁言或解除禁言用户"},
	{307, 31, "user:update-identity", "修改身份标识", model.PermissionTypeOp, "", 55, "设置或恢复用户对外展示的身份标识"},
	// 角色权限操作
	{311, 32, "role:list", "查看角色", model.PermissionTypeOp, "", 10, "查看角色列表"},
	{312, 32, "role:create", "新建角色", model.PermissionTypeOp, "", 20, "新建自定义角色"},
	{313, 32, "role:update", "编辑角色", model.PermissionTypeOp, "", 30, "编辑角色名称、说明、状态"},
	{314, 32, "role:delete", "删除角色", model.PermissionTypeOp, "", 40, "删除自定义角色"},
	{315, 32, "role:assign-permission", "配置角色权限", model.PermissionTypeOp, "", 50, "保存角色的权限勾选"},
	{316, 34, "permission:list", "查看权限目录", model.PermissionTypeOp, "", 10, "查看全量权限树"},
	{317, 34, "permission:create", "新建权限节点", model.PermissionTypeOp, "", 20, "新增权限目录、菜单或操作节点"},
	{318, 34, "permission:update", "编辑权限节点", model.PermissionTypeOp, "", 30, "修改权限节点信息与启停状态"},
	{319, 34, "permission:delete", "删除权限节点", model.PermissionTypeOp, "", 40, "删除权限节点并解除角色授权"},
	// 站点配置操作
	{321, 33, "config:list", "查看配置", model.PermissionTypeOp, "", 10, "查看站点配置项"},
	{322, 33, "config:update", "修改配置", model.PermissionTypeOp, "", 20, "修改站点配置项"},
	{323, 33, "profile:update", "编辑个人资料", model.PermissionTypeOp, "", 30, "编辑站点主人个人资料"},
}

// EnsureDefaults 幂等初始化 RBAC 种子数据：内置 admin 角色与三层权限目录。
// 所谓"幂等"：重复执行多次结果一致，不会产生重复数据，每次启动调用都安全。
func EnsureDefaults() error {
	// 1. 把种子结构体转成 model.Permission 切片
	seedPermissions := make([]model.Permission, 0, len(permissionSeeds))
	for _, seed := range permissionSeeds {
		seedPermissions = append(seedPermissions, model.Permission{
			ID:          seed.ID,
			ParentID:    seed.ParentID,
			Code:        seed.Code,
			Name:        seed.Name,
			Type:        seed.Type,
			Path:        seed.Path,
			Sort:        seed.Sort,
			Status:      model.PermissionStatusEnabled,
			Description: seed.Description,
		})
	}
	// 2. 批量插入缺失的种子权限节点：按 code 判重，已存在的节点（包括被后台软删除的）
	//    一律跳过，不覆盖后台手动维护的名称、排序、路径等配置，也避免删除后的种子重启复活。
	if err := dao.Db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoNothing: true,
	}).Create(&seedPermissions).Error; err != nil {
		return err
	}

	// 3. 创建或修正内置超级管理员角色：按 code 判重，
	//    冲突时强制恢复 is_system=1 且 status=启用，防止被误改后失效
	adminRole := model.Role{
		Code:          model.AdminRoleCode,
		Name:          "超级管理员",
		Description:   adminRoleDescription,
		Status:        model.RoleStatusEnabled,
		IsSystem:      model.RoleSystemYes,
		Sort:          0,
		PermissionIDs: "[]",
	}
	if err := dao.Db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "code"}},
		DoUpdates: clause.Assignments(map[string]any{
			"is_system": model.RoleSystemYes,
			"status":    model.RoleStatusEnabled,
		}),
	}).Create(&adminRole).Error; err != nil {
		return err
	}

	// 4. 给 admin 角色补齐全部启用中的菜单/操作权限，写入角色行的 permission_ids JSON，
	//    保证内置管理员永远拥有完整权限目录
	var adminPermIDs []int64
	if err := dao.Db.Model(&model.Permission{}).
		Where("type IN ? AND status = ?", []int8{model.PermissionTypeMenu, model.PermissionTypeOp}, model.PermissionStatusEnabled).
		Order("id ASC").
		Pluck("id", &adminPermIDs).Error; err != nil {
		return err
	}
	if err := dao.Db.Model(&model.Role{}).
		Where("code = ?", model.AdminRoleCode).
		UpdateColumn("permission_ids", model.EncodeInt64JSON(adminPermIDs)).Error; err != nil {
		return err
	}

	// 5. 兼容旧库：权限节点管理已拆分为独立菜单，把仍挂在「角色权限」菜单下的权限节点操作迁移到新菜单
	if err := migrateLegacyPermissionParents(); err != nil {
		return err
	}

	// 6. 种子数据可能变更了权限，清空身份缓存让所有用户重新加载
	rbac.InvalidateAll()
	log.Printf("RBAC 默认角色与权限目录初始化完成")
	return nil
}

// migrateLegacyPermissionParents 把旧库中挂在「角色权限」菜单下的权限节点操作迁移到「权限节点」菜单。
func migrateLegacyPermissionParents() error {
	var oldParent model.Permission
	if err := dao.Db.Where("code = ?", "menu:role").First(&oldParent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	var newParent model.Permission
	if err := dao.Db.Where("code = ?", "menu:permission").First(&newParent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	return dao.Db.Model(&model.Permission{}).
		Where("parent_id = ? AND code IN ?", oldParent.ID, []string{
			"permission:list", "permission:create", "permission:update", "permission:delete",
		}).
		Update("parent_id", newParent.ID).Error
}
