package router

import (
	chatHandler "blog/handler/chat"
	"blog/middleware"

	"github.com/gin-gonic/gin"
)

// registerChat 注册公共聊天室相关路由（外部经 /api 前缀访问）。
func registerChat(r *gin.Engine) {
	// 健康检查：GET /healthz
	r.GET("/healthz", chatHandler.Handler.Healthz)

	// 公共聊天室：历史消息（公开只读）与 WebSocket 升级
	r.GET("/messages", chatHandler.Handler.GetMessages)
	r.GET("/ws", chatHandler.Handler.WS)

	// 需要聊天室登录态（校验 JWT、封禁状态与 token_version）的接口
	authed := r.Group("")
	authed.Use(middleware.ChatAuthRequired)
	authed.GET("/chat/me", chatHandler.Handler.GetMe)
	authed.POST("/messages/:id/recall", chatHandler.Handler.RecallMessage)
	authed.POST("/reports", chatHandler.Handler.CreateReport)
	authed.POST("/logout", chatHandler.Handler.Logout)

	// 管理端聊天室治理接口：按 RBAC 权限码校验，越权返回真实 HTTP 403
	admin := r.Group("/admin")
	admin.POST("/mute", middleware.ChatRequirePermission("chat:mute", "user:mute"), chatHandler.Handler.AdminMute)
	admin.POST("/kick", middleware.ChatRequirePermission("chat:ban"), chatHandler.Handler.AdminKick)
	admin.POST("/ban", middleware.ChatRequirePermission("chat:ban", "user:ban"), chatHandler.Handler.AdminBan)
	admin.GET("/chat/banlist", middleware.ChatRequirePermission("chat:ban", "chat:list", "user:ban", "user:list"), chatHandler.Handler.AdminBanList)
	admin.POST("/chat/unban", middleware.ChatRequirePermission("chat:ban", "user:ban"), chatHandler.Handler.AdminUnban)
	admin.GET("/chat/muted", middleware.ChatRequirePermission("chat:mute", "chat:list"), chatHandler.Handler.AdminMutedList)
	admin.POST("/chat/unmute", middleware.ChatRequirePermission("chat:mute", "user:mute"), chatHandler.Handler.AdminUnmute)
	admin.GET("/chat/online", middleware.ChatRequirePermission("chat:list"), chatHandler.Handler.AdminOnlineUsers)
	admin.GET("/chat/user-comments", middleware.ChatRequirePermission("chat:list", "user:list"), chatHandler.Handler.AdminUserComments)
	admin.GET("/chat/settings", middleware.ChatRequirePermission("chat:list"), chatHandler.Handler.AdminChatSettings)
	admin.POST("/chat/mute-all", middleware.ChatRequirePermission("chat:mute"), chatHandler.Handler.AdminSetGlobalMute)
	admin.GET("/messages", middleware.ChatRequirePermission("chat:list", "user:list"), chatHandler.Handler.AdminListMessages)
	admin.DELETE("/messages/:id", middleware.ChatRequirePermission("chat:delete-message"), chatHandler.Handler.AdminDeleteMessage)
	admin.GET("/reports", middleware.ChatRequirePermission("chat:handle-report", "chat:list"), chatHandler.Handler.AdminListReports)
	admin.POST("/reports/:id/handle", middleware.ChatRequirePermission("chat:handle-report"), chatHandler.Handler.AdminHandleReport)
	admin.GET("/chat/stats", middleware.ChatRequirePermission("chat:list"), chatHandler.Handler.AdminChatStats)
}
