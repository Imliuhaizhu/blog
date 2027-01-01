#!/usr/bin/env bash
# 一键构建：打包前端 -> 把产物复制到 server/web/dist -> 嵌入并编译 Go 二进制。
# 用法：./build.sh
# 交叉编译示例：GOOS=linux GOARCH=amd64 ./build.sh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FRONT_DIR="$ROOT_DIR/front"
SERVER_DIR="$ROOT_DIR/server"
EMBED_DIR="$SERVER_DIR/web/dist"

echo "==> [1/3] 构建前端"
cd "$FRONT_DIR"
if [ -f package-lock.json ]; then
  npm ci --no-audit --no-fund
else
  npm install --no-audit --no-fund
fi
npm run build

echo "==> [2/3] 同步前端产物到 server/web/dist"
mkdir -p "$EMBED_DIR"
find "$EMBED_DIR" -mindepth 1 -maxdepth 1 ! -name '.gitkeep' -exec rm -rf {} +
cp -a "$FRONT_DIR/dist/." "$EMBED_DIR/"

echo "==> [3/3] 编译并嵌入 Go 二进制"
cd "$SERVER_DIR"
TARGET_GOOS="${GOOS:-$(go env GOOS)}"
EXT=""
if [ "$TARGET_GOOS" = "windows" ]; then
  EXT=".exe"
fi
OUTPUT_PATH="${OUTPUT:-$SERVER_DIR/blog-server$EXT}"
CGO_ENABLED=0 go build -trimpath -o "$OUTPUT_PATH" .
echo "构建完成：$OUTPUT_PATH（已嵌入前端资源）"
