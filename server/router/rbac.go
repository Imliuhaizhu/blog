package router

import (
	"blog/handler/rbac"
	"blog/middleware"

	"github.com/gin-gonic/gin"
)

// registerRBAC 注册 RBAC 分权管理相关路由：当前用户权限、权限树、角色与用户角色分配。
func registerRBAC(r *gin.Engine, admin *gin.RouterGroup) {
	// 当前登录用户的权限码与可访问后台菜单：任何已登录且能进后台的用户都可访问。
	admin.GET("/me/permissions", rbac.Handler.MePermissions)
	// 全量权限树（目录 → 菜单 → 操作），供角色权限配置页展示。
	admin.GET("/permission/tree", middleware.RequirePermission("permission:list", "role:list"), rbac.Handler.PermissionTree)
	// 权限节点管理：含停用节点的完整权限树与增删改。
	admin.GET("/permission/list", middleware.RequirePermission("permission:list", "role:list"), rbac.Handler.ListManagePermissions)
	admin.POST("/permission/create", middleware.RequirePermission("permission:create"), rbac.Handler.CreatePermission)
	admin.PUT("/permission/update", middleware.RequirePermission("permission:update"), rbac.Handler.UpdatePermission)
	admin.DELETE("/permission/:id", middleware.RequirePermission("permission:delete"), rbac.Handler.DeletePermission)
	// 角色管理与自定义角色。
	admin.GET("/role/list", middleware.RequirePermission("role:list", "user:assign-role"), rbac.Handler.ListRoles)
	admin.POST("/role/create", middleware.RequirePermission("role:create"), rbac.Handler.CreateRole)
	admin.PUT("/role/update", middleware.RequirePermission("role:update"), rbac.Handler.UpdateRole)
	admin.DELETE("/role/:id", middleware.RequirePermission("role:delete"), rbac.Handler.DeleteRole)
	admin.GET("/role/permissions", middleware.RequirePermission("role:list", "role:assign-permission"), rbac.Handler.GetRolePermissions)
	admin.PUT("/role/permissions", middleware.RequirePermission("role:assign-permission"), rbac.Handler.SaveRolePermissions)
	// 用户列表与用户角色分配。
	admin.GET("/user/list", middleware.RequirePermission("user:list"), rbac.Handler.ListUsers)
	admin.PUT("/user/roles", middleware.RequirePermission("user:assign-role"), rbac.Handler.AssignUserRoles)
	admin.PUT("/user/identity", middleware.RequirePermission("user:update-identity"), rbac.Handler.UpdateUserIdentity)

	// 前台本人展示身份选择：登录用户从自己拥有的角色中挑选最多 3 个对外展示。
	userGroup := r.Group("/user")
	userGroup.Use(middleware.AuthRequired)
	userGroup.GET("/identities", rbac.Handler.GetMyIdentities)
	userGroup.PUT("/identities", rbac.Handler.UpdateMyIdentities)
}
