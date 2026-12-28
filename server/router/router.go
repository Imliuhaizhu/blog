package router

import (
	"blog/middleware"

	"github.com/gin-gonic/gin"
)

// Register 按功能域注册全部 HTTP 路由。
func Register(r *gin.Engine) {
	// /admin 路由组统一要求登录；具体接口再按 RBAC 权限码逐条校验。
	admin := r.Group("/admin")
	admin.Use(middleware.AuthRequired)

	registerAccount(r, admin)
	registerArticle(r, admin)
	registerComment(r, admin)
	registerProfile(r, admin)
	registerCategory(r, admin)
	registerTag(r, admin)
	registerConfig(r, admin)
	registerRBAC(r, admin)
	registerChat(r)
	registerCyberDebate(r)
}
