package main

import (
	"blog/helper"
	"blog/web"
	"context"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

type apiRequestContextKey struct{}

// frontendFS 指向嵌入二进制的前端构建产物根目录（web/dist）。
var frontendFS = func() fs.FS {
	sub, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		panic("初始化嵌入前端资源失败: " + err.Error())
	}
	return sub
}()

// apiPrefixMiddleware 包裹整个 Gin 引擎，在路由匹配之前把前端统一使用的 /api/xxx
// 重写为后端路由 /xxx，因此同一个 Go HTTP 服务即可同时托管前端页面和 API，无需额外反向代理。
func apiPrefixMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPath := r.URL.Path
		if requestPath == "/api" {
			ctx := context.WithValue(r.Context(), apiRequestContextKey{}, true)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if strings.HasPrefix(requestPath, "/api/") {
			rewritten := strings.TrimPrefix(requestPath, "/api")
			if rewritten == "" {
				rewritten = "/"
			}
			cloned := r.Clone(r.Context())
			cloned.URL.Path = rewritten
			cloned.URL.RawPath = ""
			cloned = cloned.WithContext(context.WithValue(cloned.Context(), apiRequestContextKey{}, true))
			next.ServeHTTP(w, cloned)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isAPIRequest(c *gin.Context) bool {
	marked, _ := c.Request.Context().Value(apiRequestContextKey{}).(bool)
	return marked
}

// serveFrontend 是未命中后端 API 路由时的兜底处理：
//   - /api/... 未命中返回 JSON 404，不返回前端页面；
//   - 命中嵌入静态文件时按文件类型返回并设置缓存头；
//   - 带扩展名的缺失静态资源返回 404；
//   - 其余 GET/HEAD 路径回退到 index.html，交给 Vue Router 处理（/admin、/article/1 等）。
func serveFrontend(c *gin.Context) {
	if isAPIRequest(c) {
		c.JSON(http.StatusNotFound, helper.Resp{Code: http.StatusNotFound, Msg: "接口不存在", Data: nil})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.JSON(http.StatusNotFound, helper.Resp{Code: http.StatusNotFound, Msg: "接口不存在", Data: nil})
		return
	}

	cleanPath := path.Clean("/" + c.Request.URL.Path)
	rel := strings.TrimPrefix(cleanPath, "/")
	if rel == "" || rel == "." {
		rel = "index.html"
	}
	if info, err := fs.Stat(frontendFS, rel); err == nil && !info.IsDir() {
		setStaticCacheHeader(c, rel)
		http.FileServer(http.FS(frontendFS)).ServeHTTP(c.Writer, c.Request)
		return
	}
	if path.Ext(rel) != "" {
		http.NotFound(c.Writer, c.Request)
		return
	}

	indexHTML, err := fs.ReadFile(frontendFS, "index.html")
	if err != nil {
		c.String(http.StatusServiceUnavailable, "前端资源尚未构建：请在项目根目录运行 ./build.sh 或 ./build.ps1 后重新启动服务")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
}

func setStaticCacheHeader(c *gin.Context, rel string) {
	switch {
	case rel == "index.html":
		c.Header("Cache-Control", "no-cache")
	case strings.HasPrefix(rel, "assets/"):
		// Vite 构建出的 assets 文件名带内容哈希，可长期缓存。
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	default:
		c.Header("Cache-Control", "public, max-age=86400")
	}
}
