package router

import (
	"blog/handler/category"
	"blog/middleware"

	"github.com/gin-gonic/gin"
)

// registerCategory 注册分类相关路由：前台分类列表与后台分类管理。
func registerCategory(r *gin.Engine, admin *gin.RouterGroup) {
	// 前台分类列表（扁平结构，前端按 parent_id 组装成树）：GET /get_category_list。
	r.GET("/get_category_list", category.Front.GetCategoryList)

	// 后台分类管理。
	admin.GET("/category/list", middleware.RequirePermission("category:list"), category.Admin.List)
	admin.POST("/category", middleware.RequirePermission("category:create"), category.Admin.Create)
	admin.PUT("/category/:id", middleware.RequirePermission("category:update"), category.Admin.Update)
	admin.DELETE("/category/:id", middleware.RequirePermission("category:delete"), category.Admin.Delete)
}
