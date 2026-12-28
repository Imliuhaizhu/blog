package rbac

import (
	api "blog/api/rbac"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	"blog/dao/rbac"
	"blog/helper"
	"sort"

	"github.com/gin-gonic/gin"
)

// MePermissions 返回当前登录用户的权限码与可访问后台菜单：GET /admin/me/permissions
// 后台前端登录后调用它：menus 用来渲染侧边栏，permissions 权限码用来控制按钮/操作的显隐。
func (handler) MePermissions(c *gin.Context) {
	// 1. 从 Gin 上下文取出登录信息，这份信息由鉴权中间件解析 JWT 后写入
	info, ok := auth.Get(c)
	if !ok {
		// 没登录成功，直接返回 401（未认证）
		helper.Error(c, 401, "请先登录")
		return
	}

	// 2. 加载该用户的 RBAC 身份：是否超级管理员 + 拥有的权限码集合
	//    LoadIdentity 内部有 30 秒内存缓存，命中缓存时不会查库
	identity, err := rbac.LoadIdentity(info.UID)
	if err != nil {
		helper.Error(c, 1, "获取权限信息失败")
		return
	}

	// 3. 查出全量启用状态的"菜单"和"操作"两类权限（目录类型不参与返回），
	//    这里不关联用户表和角色表，而是查出来后按用户身份在内存里过滤
	var perms []model.Permission
	if err := dao.Db.Model(&model.Permission{}).
		// 只取需要的列，避免把 description 等无用字段读出来
		Select("permission.id, permission.code, permission.name, permission.type, permission.path, permission.sort").
		// 自连接父节点 d：为了后面按"父节点的 sort"排序
		// permission 是子节点，d 是它的父节点，关联条件 d.id = permission.parent_id
		Joins("LEFT JOIN permission AS d ON d.id = permission.parent_id").
		// WHERE status = 启用 AND type IN (菜单, 操作)
		Where("permission.status = ? AND permission.type IN ?",
			model.PermissionStatusEnabled,
			[]int8{model.PermissionTypeMenu, model.PermissionTypeOp}).
		// 排序：先按父节点 sort（父节点不存在时 NULL 用 COALESCE 当 0），再按自身 sort，最后按 id 兜底。
		// 这样同一目录下的菜单会排在一起，顺序与权限配置页一致
		Order("COALESCE(d.sort, 0) ASC, permission.sort ASC, permission.id ASC").
		Find(&perms).Error; err != nil {
		helper.Error(c, 1, "获取权限信息失败")
		return
	}

	// 4. 初始化结果容器。用 make(..., 0) 保证 JSON 序列化成 [] 而不是 null，前端好处理
	menus := make([]api.MenuNode, 0) // 可访问的后台菜单（只装 type=菜单 的）
	codes := make([]string, 0)       // 权限码（菜单 + 操作都装）

	// 5. 遍历全量权限，逐个判断当前用户有没有资格拥有
	for _, p := range perms {
		// 超级管理员默认拥有全部权限；普通用户查自己的权限码集合里有没有这个 code
		allowed := identity.IsAdmin
		if !allowed {
			// 读取 map 的双返回值写法：第二个值表示 key 是否存在，这里只关心"在不在"所以值用 _ 丢弃
			_, allowed = identity.Permissions[p.Code]
		}
		if !allowed {
			continue // 没资格，跳过
		}
		// 有资格：权限码收进 codes
		codes = append(codes, p.Code)
		// 只有"菜单"类型才进 menus；"操作"类型只记录权限码，前端用来控制按钮显隐
		if p.Type == model.PermissionTypeMenu {
			menus = append(menus, api.MenuNode{
				ID:   p.ID,
				Code: p.Code,
				Name: p.Name,
				Path: p.Path,
				Sort: p.Sort,
			})
		}
	}
	// 6. 权限码按字典序排序，保证每次返回顺序稳定
	sort.Strings(codes)

	// 7. 组装响应：是否管理员 + 权限码 + 菜单，统一走 helper.Success
	helper.Success(c, api.MePermissionsResp{
		IsAdmin:     identity.IsAdmin,
		Permissions: codes,
		Menus:       menus,
	}, "获取权限信息成功")
}

// PermissionTree 返回启用状态的全量权限树，供角色权限配置页展示。
// 请求示例：GET /admin/permission/tree
func (handler) PermissionTree(c *gin.Context) {
	// 查出所有启用状态的权限节点（平铺列表，按 sort、id 排好序）
	var rows []model.Permission
	if err := dao.Db.Model(&model.Permission{}).
		Where("status = ?", model.PermissionStatusEnabled).
		Order("sort ASC, id ASC").
		Find(&rows).Error; err != nil {
		helper.Error(c, 1, "获取权限目录失败")
		return
	}
	// 把平铺列表组装成 目录 → 菜单 → 操作 三层树后返回
	helper.Success(c, api.PermissionTreeResp{List: buildPermissionTree(rows)}, "获取权限目录成功")
}

// buildPermissionTree 把扁平的权限节点组装为 目录 → 菜单 → 操作 三层树。
// 输入 rows 已按 sort、id 排好序，所以各层子节点顺序保持稳定。
func buildPermissionTree(rows []model.Permission) []api.PermissionNode {
	opsByMenu := make(map[int64][]api.PermissionNode) // key=菜单ID，value=该菜单下的操作节点
	var dirs []model.Permission
	var menus []model.Permission
	// 第一遍：按类型把节点分到"目录"和"菜单"两组，操作节点留到第二遍按 parent_id 归组
	for _, p := range rows {
		switch p.Type {
		case model.PermissionTypeDir:
			dirs = append(dirs, p)
		case model.PermissionTypeMenu:
			menus = append(menus, p)
		}
	}
	// 第二遍：操作节点按 parent_id 挂到对应菜单下（parent_id 就是所属菜单的 ID）
	for _, p := range rows {
		if p.Type != model.PermissionTypeOp {
			continue
		}
		opsByMenu[p.ParentID] = append(opsByMenu[p.ParentID], toPermissionNode(p, nil))
	}
	// 第三遍：给每个菜单带上它的操作子节点，再按 parent_id 挂到对应目录下
	menusByDir := make(map[int64][]api.PermissionNode)
	for _, p := range menus {
		children := opsByMenu[p.ID]
		if children == nil {
			children = []api.PermissionNode{} // 没有操作节点时也要是空切片，保证 JSON 是 [] 而不是 null
		}
		menusByDir[p.ParentID] = append(menusByDir[p.ParentID], toPermissionNode(p, children))
	}
	// 第四遍：组装顶层目录，每个目录带上它的菜单子节点
	tree := make([]api.PermissionNode, 0, len(dirs))
	for _, p := range dirs {
		children := menusByDir[p.ID]
		if children == nil {
			children = []api.PermissionNode{}
		}
		tree = append(tree, toPermissionNode(p, children))
	}
	return tree
}

// toPermissionNode 把数据库模型 model.Permission 转成接口响应结构 api.PermissionNode，
// 避免把数据库模型直接暴露给前端。
func toPermissionNode(p model.Permission, children []api.PermissionNode) api.PermissionNode {
	return api.PermissionNode{
		ID:          p.ID,
		ParentID:    p.ParentID,
		Code:        p.Code,
		Name:        p.Name,
		Type:        p.Type,
		Path:        p.Path,
		Sort:        p.Sort,
		Status:      p.Status,
		Description: p.Description,
		Children:    children,
	}
}
