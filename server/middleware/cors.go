package middleware

import (
	appconfig "blog/config"
	"blog/dao"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

func loadAllowedCORSOrigins() map[string]struct{} {
	set := make(map[string]struct{})
	add := func(origin string) {
		normalized := strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
		if normalized != "" {
			set[normalized] = struct{}{}
		}
	}
	raw, ok := dao.ConfigValue("security.cors_allowed_origins")
	if ok && strings.TrimSpace(raw) != "" {
		for _, item := range strings.Split(raw, ",") {
			add(item)
		}
		return set
	}
	if base := appconfig.GetPublicBaseURL(); base != "" {
		add(base)
		add(dao.ConfigString("site.frontend_url", base))
		return set
	}
	add(dao.ConfigString("site.frontend_url", "http://localhost:5173"))
	add("http://localhost:5173")
	add("http://127.0.0.1:5173")
	add("http://localhost:5174")
	add("http://127.0.0.1:5174")
	return set
}

var (
	allowedCORSOriginsMu sync.RWMutex
	allowedCORSOrigins   = make(map[string]struct{})
)

// InitCORS 在数据库初始化完成后加载跨域白名单；服务启动时调用一次。
func InitCORS() {
	origins := loadAllowedCORSOrigins()
	allowedCORSOriginsMu.Lock()
	allowedCORSOrigins = origins
	allowedCORSOriginsMu.Unlock()
}

func isAllowedCORSOrigin(origin string) bool {
	normalized := strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
	allowedCORSOriginsMu.RLock()
	_, ok := allowedCORSOrigins[normalized]
	allowedCORSOriginsMu.RUnlock()
	return ok
}

// CORS 只对白名单内的前端 Origin 回显跨域响应头，不再放行任意来源。
// 白名单由 config 表 security.cors_allowed_origins 配置，未配置时默认站点地址与本地开发端口。
func CORS(c *gin.Context) {
	origin := strings.TrimSpace(c.GetHeader("Origin"))
	if origin != "" && isAllowedCORSOrigin(origin) {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Vary", "Origin")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "600")
	}
	// 浏览器发送跨域写请求前会先发一个 OPTIONS 预检请求，这里直接返回 204。
	if c.Request.Method == http.MethodOptions {
		c.AbortWithStatus(http.StatusNoContent)
		return
	}
	c.Next()
}
