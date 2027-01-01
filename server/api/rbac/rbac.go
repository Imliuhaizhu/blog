package rbac

import "time"

// MePermissionsReq 无请求参数，返回当前登录用户的权限集合与可访问菜单。
type MePermissionsReq struct{}

// MenuNode 是当前用户可访问的后台菜单项。
type MenuNode struct {
	ID   int64  `json:"id" description:"菜单权限节点 ID"`
	Code string `json:"code" description:"菜单权限码，如 menu:article"`
	Name string `json:"name" description:"菜单名称"`
	Path string `json:"path" description:"前端路由路径"`
	Sort int32  `json:"sort" description:"排序值，越小越靠前"`
}

// MePermissionsResp 是当前用户权限信息响应。
type MePermissionsResp struct {
	IsAdmin     bool       `json:"is_admin" description:"是否为内置超级管理员"`
	Permissions []string   `json:"permissions" description:"当前用户拥有的菜单与操作权限码列表"`
	Menus       []MenuNode `json:"menus" description:"当前用户可访问的后台菜单列表"`
}

// PermissionNode 是权限树节点，目录 → 菜单 → 操作 三层结构。
type PermissionNode struct {
	ID          int64            `json:"id" description:"权限节点 ID"`
	ParentID    int64            `json:"parent_id" description:"父节点 ID，目录为 0"`
	Code        string           `json:"code" description:"权限标识"`
	Name        string           `json:"name" description:"权限名称"`
	Type        int8             `json:"type" description:"节点类型：1目录 2菜单 3操作"`
	Path        string           `json:"path" description:"前端路由，仅菜单使用"`
	Sort        int32            `json:"sort" description:"同级排序值"`
	Status      int8             `json:"status" description:"状态：1启用 0停用"`
	Description string           `json:"description" description:"权限说明"`
	Children    []PermissionNode `json:"children,omitempty" description:"子节点列表"`
}

// PermissionTreeReq 无请求参数。
type PermissionTreeReq struct{}

// PermissionTreeResp 是全量权限树响应。
type PermissionTreeResp struct {
	List []PermissionNode `json:"list" description:"权限树，顶层为目录节点"`
}

// PermissionListReq 无请求参数。
type PermissionListReq struct{}

// PermissionListResp 是权限节点管理页的完整权限树响应，包含已停用节点。
type PermissionListResp struct {
	List []PermissionNode `json:"list" description:"完整权限树，包含已停用节点，顶层为目录节点"`
}

// PermissionCreateReq 是新建权限节点请求体。
type PermissionCreateReq struct {
	ParentID    int64  `json:"parent_id" description:"父节点 ID：目录填 0，菜单填所属目录 ID，操作填所属菜单 ID"`
	Code        string `json:"code" binding:"required" description:"权限标识，需与代码鉴权使用的权限码一致，全局唯一"`
	Name        string `json:"name" binding:"required" description:"权限名称"`
	Type        int8   `json:"type" binding:"required" description:"节点类型：1目录 2菜单 3操作"`
	Path        string `json:"path" description:"前端路由路径，仅菜单类型使用"`
	Sort        int32  `json:"sort" description:"同级排序值，越小越靠前"`
	Status      *int8  `json:"status" description:"状态：1启用 0停用，不传默认启用"`
	Description string `json:"description" description:"权限说明"`
}

// PermissionCreateResp 是新建权限节点响应。
type PermissionCreateResp struct {
	Permission PermissionNode `json:"permission" description:"新建的权限节点"`
}

// PermissionUpdateReq 是编辑权限节点请求体，节点类型创建后不可修改。
type PermissionUpdateReq struct {
	ID          int64  `json:"id" binding:"required" description:"权限节点 ID"`
	ParentID    int64  `json:"parent_id" description:"父节点 ID：目录填 0，菜单填所属目录 ID，操作填所属菜单 ID"`
	Code        string `json:"code" binding:"required" description:"权限标识，需与代码鉴权使用的权限码一致，全局唯一"`
	Name        string `json:"name" binding:"required" description:"权限名称"`
	Path        string `json:"path" description:"前端路由路径，仅菜单类型使用"`
	Sort        int32  `json:"sort" description:"同级排序值，越小越靠前"`
	Status      *int8  `json:"status" description:"状态：1启用 0停用，不传保持不变；停用会同步停用下级节点"`
	Description string `json:"description" description:"权限说明"`
}

// PermissionUpdateResp 是编辑权限节点响应。
type PermissionUpdateResp struct{}

// PermissionDeleteReq 是删除权限节点请求体，ID 来自路径参数。
type PermissionDeleteReq struct {
	ID int64 `json:"-" description:"权限节点 ID"`
}

// PermissionDeleteResp 是删除权限节点响应。
type PermissionDeleteResp struct{}

// RoleItem 是角色列表条目。
type RoleItem struct {
	ID              int64  `json:"id" description:"角色 ID"`
	Code            string `json:"code" description:"角色编码"`
	Name            string `json:"name" description:"角色名称"`
	Description     string `json:"description" description:"角色说明"`
	Status          int8   `json:"status" description:"状态：1启用 0停用"`
	IsSystem        int8   `json:"is_system" description:"是否内置：1是 0否"`
	Sort            int32  `json:"sort" description:"排序值"`
	UserCount       int64  `json:"user_count" description:"绑定该角色的用户数"`
	PermissionCount int64  `json:"permission_count" description:"该角色关联的权限数（菜单+操作）"`
}

// RoleListReq 无请求参数。
type RoleListReq struct{}

// RoleListResp 是角色列表响应。
type RoleListResp struct {
	List []RoleItem `json:"list" description:"角色列表"`
}

// RoleCreateReq 是新建自定义角色请求体，角色编码由服务端自动生成。
type RoleCreateReq struct {
	Name           string `json:"name" binding:"required" description:"角色名称，不能与已有角色重名"`
	Description    string `json:"description" description:"角色说明"`
	TemplateRoleID int64  `json:"template_role_id" description:"复制权限模板的角色 ID，0 表示空白角色"`
}

// RoleCreateResp 是新建角色后的响应。
type RoleCreateResp struct {
	Role RoleItem `json:"role" description:"新建的角色"`
}

// RoleUpdateReq 是编辑自定义角色请求体。
type RoleUpdateReq struct {
	ID          int64  `json:"id" binding:"required" description:"角色 ID"`
	Name        string `json:"name" binding:"required" description:"角色名称"`
	Description string `json:"description" description:"角色说明"`
	Status      *int8  `json:"status" description:"状态：1启用 0停用，不传则保持不变"`
}

// RoleUpdateResp 是编辑角色响应。
type RoleUpdateResp struct{}

// RoleDeleteReq 是删除角色请求体，ID 来自路径参数。
type RoleDeleteReq struct {
	ID int64 `json:"-" description:"角色 ID"`
}

// RoleDeleteResp 是删除角色响应。
type RoleDeleteResp struct{}

// RolePermissionsReq 是查询角色已授权限的请求参数。
type RolePermissionsReq struct {
	RoleID int64 `form:"role_id" binding:"required" description:"角色 ID"`
}

// RolePermissionsResp 是角色已授权限 ID 列表响应。
type RolePermissionsResp struct {
	RoleID        int64   `json:"role_id" description:"角色 ID"`
	PermissionIDs []int64 `json:"permission_ids" description:"已授权的权限节点 ID 列表（菜单+操作）"`
}

// RoleSavePermissionsReq 是保存角色权限配置请求体，覆盖式保存。
type RoleSavePermissionsReq struct {
	RoleID        int64   `json:"role_id" binding:"required" description:"角色 ID"`
	PermissionIDs []int64 `json:"permission_ids" description:"勾选的权限节点 ID 列表"`
}

// RoleSavePermissionsResp 是保存角色权限配置响应。
type RoleSavePermissionsResp struct{}

// AdminUserListReq 是后台用户列表查询参数。
type AdminUserListReq struct {
	Keyword  string `form:"keyword" description:"按用户 ID、昵称或邮箱搜索的关键词"`
	RoleID   int64  `form:"role_id" description:"按角色筛选的角色 ID，0 表示不筛选"`
	Page     int    `form:"page" description:"页码，默认 1"`
	PageSize int    `form:"page_size" description:"每页条数，默认 20，最大 50"`
}

// UserRoleItem 是用户绑定的角色简要信息。
type UserRoleItem struct {
	ID     int64  `json:"id" description:"角色 ID"`
	Code   string `json:"code" description:"角色编码"`
	Name   string `json:"name" description:"角色名称"`
	Status int8   `json:"status" description:"角色状态：1启用 0停用"`
}

// UserIdentityItem 是一条对外展示身份配置：role_id 大于 0 表示来源于角色，否则为自定义头衔。
type UserIdentityItem struct {
	RoleID int64  `json:"role_id" description:"来源角色 ID；为 0 表示自定义头衔"`
	Name   string `json:"name" description:"展示名称：来源于角色时为角色名称，自定义时为头衔文本"`
}

// AdminUserItem 是后台用户列表条目。
type AdminUserItem struct {
	ID                 int64              `json:"id" description:"用户 ID"`
	Nickname           string             `json:"nickname" description:"用户昵称"`
	Email              string             `json:"email" description:"脱敏后的邮箱地址"`
	Roles              []UserRoleItem     `json:"roles" description:"用户绑定的角色列表"`
	IsAdmin            bool               `json:"is_admin" description:"是否为内置超级管理员"`
	Identities         []string           `json:"identities" description:"当前对外展示的身份标识列表（最多 3 个），空表示普通读者"`
	DefaultIdentities  []string           `json:"default_identities" description:"未显式选择时默认展示的角色名列表（最多 3 个）"`
	SelectedIdentities []UserIdentityItem `json:"selected_identities" description:"用户当前显式选择的展示身份列表，空表示跟随默认角色身份"`
	Status             string             `json:"status" description:"账号状态：normal 正常，banned 已封禁"`
	BannedUntil        *time.Time         `json:"banned_until" description:"封禁截止时间，永久封禁或未封禁为 null"`
	MutedUntil         *time.Time         `json:"muted_until" description:"禁言截止时间，未禁言或已到期为 null"`
	CreatedAt          time.Time          `json:"created_at" description:"注册时间"`
}

// AdminUserListResp 是后台用户列表响应。
type AdminUserListResp struct {
	List  []AdminUserItem `json:"list" description:"用户列表"`
	Total int64           `json:"total" description:"符合条件的用户总数"`
}

// AssignUserRolesReq 是给用户分配角色的请求体，覆盖式保存。
type AssignUserRolesReq struct {
	UserID  int64   `json:"user_id" binding:"required" description:"目标用户 ID"`
	RoleIDs []int64 `json:"role_ids" description:"分配的角色 ID 列表，空数组表示解除全部角色"`
}

// AssignUserRolesResp 是给用户分配角色响应。
type AssignUserRolesResp struct{}

// UpdateUserIdentityReq 是修改用户展示身份的请求体。
type UpdateUserIdentityReq struct {
	UserID     int64              `json:"user_id" binding:"required" description:"目标用户 ID"`
	Identities []UserIdentityItem `json:"identities" description:"展示身份列表，按顺序最多 3 个；空数组表示恢复默认角色身份"`
}

// UpdateUserIdentityResp 是修改用户展示身份响应。
type UpdateUserIdentityResp struct {
	UserID     int64    `json:"user_id" description:"目标用户 ID"`
	Identities []string `json:"identities" description:"保存后实际对外展示的身份标识列表"`
}

// GetMyIdentitiesReq 无请求参数。
type GetMyIdentitiesReq struct{}

// GetMyIdentitiesResp 是当前登录用户可配置的展示身份信息。
type GetMyIdentitiesResp struct {
	Identities        []string           `json:"identities" description:"当前实际对外展示的身份标识列表"`
	DefaultIdentities []string           `json:"default_identities" description:"未显式选择时默认展示的角色名列表（最多 3 个）"`
	Selected          []UserIdentityItem `json:"selected" description:"当前显式选择的展示身份列表，空表示跟随默认角色身份"`
	AvailableRoles    []UserIdentityItem `json:"available_roles" description:"本人拥有的启用角色列表，可供选择展示"`
}

// UpdateMyIdentitiesReq 是本人修改自己展示身份的请求体。
type UpdateMyIdentitiesReq struct {
	Identities []UserIdentityItem `json:"identities" description:"选择的展示身份列表，按顺序最多 3 个；仅允许本人拥有的启用角色与已有的自定义头衔；空数组表示恢复默认角色身份"`
}

// UpdateMyIdentitiesResp 是本人修改展示身份响应。
type UpdateMyIdentitiesResp struct {
	Identities []string `json:"identities" description:"保存后实际对外展示的身份标识列表"`
}
