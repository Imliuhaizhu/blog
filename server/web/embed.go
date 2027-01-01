// Package web 通过 go:embed 把打包后的前端产物嵌入 Go 二进制。
package web

import "embed"

// Dist 是前端构建产物目录；由根目录 build.sh / build.ps1 在编译前自动填充 server/web/dist。
// all: 前缀保证即使目录中只有占位文件 .gitkeep 也能通过编译。
//
//go:embed all:dist
var Dist embed.FS
