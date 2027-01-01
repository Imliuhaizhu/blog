# 博客系统

当前版本：**v1.0.0**

一个个人技术博客系统，包含文章、分类、标签、评论、个人资料、RBAC 后台、公共聊天室、AI 评论审阅、AI 文章助手和「赛博斗蛐蛐」AI 辩论。

- 后端：Go + Gin + GORM + SQLite（纯 Go 驱动，无需 CGO）
- 前端：Vue 3 + Vite + Naive UI + Vditor，构建产物通过 `go:embed` 嵌入 Go 二进制
- 部署：单个 Go 二进制同时提供页面、API、WebSocket 与上传文件，运行环境无需 Nginx 和 Node.js
- 命令行：`urfave/cli/v3`，提供 `http`、`export`、`import`、`create-admin` 子命令
- 可选外部服务：SMTP 邮箱、DeepSeek API

> 项目定位为个人学习与自用，公共聊天室及 AI 内容尚未具备公开运营所需的实名核验、第三方审核等能力，公网开放前请阅读文末「上线提醒」。

## 在线演示

- 博客地址：<http://120.79.138.168/>
- 登录地址：<http://120.79.138.168/login>
- 演示账号：`demo@demo.com`
- 演示密码：`demo123`

> 演示环境使用公共账号且暂未启用 HTTPS，请勿填写或保存个人敏感信息。

## 功能概览

- **博客前台**：首页站点信息与个人资料、文章分页/分类/标签/关键字筛选、Markdown 详情、点赞、浏览量去重统计、阅读排行、个人置顶、评论、协议页面、明暗主题。
- **账号体系**：邮箱验证码注册、邮箱 + 密码登录、找回密码、JWT 鉴权、登录/注册限流、`token_version` 失效机制（同一账号全局单端登录，新登录立即使旧设备令牌与聊天连接失效）、个人资料与头像、展示身份、改密、换绑邮箱；邮箱 AES-GCM 加密存储。
- **内容管理**：文章增删改查、草稿/发布、图片上传、分类、标签、个人置顶、文章 AI 补全/润色；评论先审后发。
- **评论审阅**：本地规则预检 + DeepSeek 审阅（通过/驳回/存疑）+ 人工复核，支持批量处理、重审、审核日志；发表有冷却时间、每日上限、IP 限流。
- **RBAC 后台**：内置超级管理员 `admin`，支持自定义角色、三级权限树、角色授权、用户角色分配、权限节点管理、审计日志、站点配置管理与展示身份设置。
- **公共聊天室**：WebSocket 实时消息、历史分页、断线补发、在线人数、引用回复、2 分钟撤回、举报、敏感词与限流、禁言/踢人/封禁、全员禁言；后台支持消息、举报、黑名单、禁言名单管理。
- **赛博斗蛐蛐**：AI 正反方辩论（标准 4v4 / 快速 2v2）、主持人串场、中立评委裁决、SSE 实时推送，受开关、额度、并发、冷却与限流约束。

## 目录结构

```text
blog/
├─ build.sh / build.ps1   一键构建：打包前端 -> 同步到 server/web/dist -> 编译嵌入
├─ server/                Go 后端（main.go、frontend.go、web/、handler/、dao/ 等）
│  ├─ data/               SQLite 数据目录（运行时生成，不提交）
│  ├─ uploads/            上传文件目录（运行时生成，不提交）
│  └─ web/dist/           编译期前端产物（构建脚本生成，只保留 .gitkeep）
├─ front/                 Vue 3 前端源码（src/、dist/ 等）
└─ README.md
```

## 环境要求

| 组件 | 要求 |
| --- | --- |
| Go | 1.27 及以上 |
| Node.js | 仅构建/前端开发阶段需要，`^20.19.0` 或 `>=22.12.0`；部署服务器不需要 |
| 数据库 | SQLite，已内嵌于 Go 二进制，无需安装数据库服务 |
| 运行依赖 | 无 Nginx、无 Node.js、无 CGO |

## 本地开发

### 1. 启动后端

```bash
cd server
cp .env.example .env   # 首次配置数据库路径、密钥等
go run . http
```

- 必须从 `server/` 目录执行（`.env`、`data/`、`uploads/` 均相对于工作目录）。
- 启动时自动执行 `AutoMigrate` 建表/补字段、写入默认配置和 RBAC 种子，不会清空已有数据。
- SQLite 默认文件为 `server/data/blog.db`（`DB_PATH` 配置），启用 WAL 模式，`-wal`、`-shm` 文件不要手动删除。
- 健康检查：`curl http://127.0.0.1:8008/healthz`。

### 2. 创建管理员 / 后台用户

```bash
cd server
go run . create-admin
```

按提示输入邮箱和密码（不回显）。不传角色参数时默认创建超级管理员；也可以通过 `--role` / `-r` 指定一个或多个已启用的角色（角色编码或角色名称，可逗号分隔或重复传参）创建普通后台用户：

```bash
# 超级管理员（默认绑定 admin 角色）
go run . create-admin -e admin@example.com -p '你的强密码' -n 站点管理员

# 普通后台用户：按角色编码或名称指定
go run . create-admin -e reviewer@example.com -p '你的强密码' --role 评论审核员
go run . create-admin -e writer@example.com -p '你的强密码' -n 小编 -r custom_1,custom_2
go run . create-admin -e editor@example.com -p '你的强密码' -r 文章写手 -r 聊天室房管
```

- 不传 `--role`：绑定内置 `admin` 角色，默认昵称“超级管理员”。
- 指定非管理员角色：只绑定指定角色，默认昵称“后台用户”；能访问哪些后台菜单和接口由角色权限决定，可在后台「角色权限」中调整授权。
- `--role` 支持角色编码、角色名称或角色 ID；角色不存在或已停用会报错。
- 密码与前台注册/登录采用相同哈希方式；邮箱已存在时会报错，不会修改已有账号。

### 3. 本地免 SMTP 验证码（可选）

默认 `email.dev_mode=false`。没有 SMTP 时可用任意 SQLite 客户端开启开发模式（约 3 秒生效）：

```bash
sqlite3 data/blog.db "UPDATE config SET value='true' WHERE name='email.dev_mode';"
```

生产环境必须配置真实 SMTP 并设回 `false`。

### 4. 前端开发（可选）

```bash
cd front
npm install
npm run dev
```

- 访问 `http://localhost:5173`（前台）和 `http://localhost:5173/admin`（后台）。
- Vite 仅用于开发调试，把 `/api`、`/uploads`、`/ws` 原样代理到 `http://127.0.0.1:8008`；可通过 `VITE_API_TARGET` 修改代理目标。
- 生产环境不需要启动 Vite，前端产物会嵌入 Go 二进制。

## 一键构建（前端自动嵌入）

项目根目录执行：

```bash
./build.sh          # Linux / macOS / Git Bash
.\build.ps1         # Windows PowerShell
```

脚本自动完成：`front/` 下 `npm ci && npm run build` → 同步 `front/dist/` 到 `server/web/dist/` → `CGO_ENABLED=0 go build`，输出 `server/blog-server`（Windows 为 `server/blog-server.exe`）。

交叉编译 Linux 二进制：

```bash
GOOS=linux GOARCH=amd64 ./build.sh
```

> 构建机需要 Node.js 打包前端，生成的二进制已包含前端资源；目标服务器不需要 Node.js。

## 生产部署（单二进制）

部署目录只需：

```text
/opt/blog/server/
├─ blog-server        编译后的可执行文件（已嵌入前端）
├─ .env               配置（建议 chmod 600）
├─ data/              SQLite 数据库目录（运行用户可写）
└─ uploads/           上传文件目录（运行用户可写）
```

`.env` 关键配置：

| 变量 | 说明 |
| --- | --- |
| `DB_PATH` | SQLite 文件路径，默认 `./data/blog.db` |
| `SERVER_HOST` / `SERVER_PORT` | 监听地址与端口；直接对外访问设 `0.0.0.0`，默认 `127.0.0.1:8008` |
| `PUBLIC_BASE_URL` | 站点对外访问地址（如 `http://120.79.138.168`），用于首次初始化 `site.frontend_url`、CORS 与聊天室 WS Origin 白名单的默认值；本地开发留空即可 |
| `JWT_SECRET` | 至少 32 字节随机字符串 |
| `DATA_ENCRYPTION_KEY` | Base64 编码的 16/24/32 字节密钥，必须备份，丢失后邮箱密文无法解密 |
| `DB_LOG_LEVEL` | `silent` / `error` / `warn`（默认）/ `info` |
| `TRUSTED_PROXIES` | 仅部署在反向代理后才填写，直接访问保持留空 |
| `SMTP_PASSWORD` / `DEEPSEEK_API_KEY` | 可选，分别为 SMTP 授权码和 DeepSeek API Key |

systemd 示例 `/etc/systemd/system/blog-server.service`：

```ini
[Unit]
Description=Blog Go Server
After=network.target

[Service]
Type=simple
User=blog
Group=blog
WorkingDirectory=/opt/blog/server
ExecStart=/opt/blog/server/blog-server http
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
```

启动并验证：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now blog-server
curl http://127.0.0.1:8008/healthz
```

- 浏览器直接访问 `http://服务器地址:8008`，前端页面与 `/api`、`/ws`、`/uploads` 均由同一个 Go 端口提供。
- 防火墙放行后端监听端口（默认 `8008`），SQLite 数据在 `data/` 目录，无需开放数据库端口。
- 首次上线后通过后台「站点配置」（`/admin/configs`）修改站点标题、`site.frontend_url`、WS Origin 白名单 `chat.allowed_origins`、SMTP、AI 配置等；生产环境将 `email.dev_mode` 设为 `false`。首次建库前在 `.env` 配置好 `PUBLIC_BASE_URL`，上述地址类默认配置会自动初始化为线上地址；已存在的配置项不会被重新初始化，需在后台手动修改。
- 公共网络部署建议使用 HTTPS/WSS；若置于反向代理后，再配置 `TRUSTED_PROXIES` 与相应 CORS/Origin 白名单。

## 命令行

以下命令在 `server/` 目录执行；生产环境使用 `./blog-server <命令>`。

| 命令 | 用途 |
| --- | --- |
| `http` | 启动 HTTP 服务（页面 + API + WebSocket） |
| `export [-o 文件] [--schema-only\|-s]` | 导出 SQL 文件：默认表结构 + 全部数据；`--schema-only` 只导出空表结构 |
| `import -i <文件.sql>` | 停止服务后执行 SQL 文件重建 SQLite 库，覆盖前自动备份原库 |
| `create-admin [-e 邮箱] [-p 密码] [-n 昵称] [-r 角色]...` | 创建后台用户；不传 `--role` 默认超级管理员，可指定一个或多个角色 |

### 导出 / 导入

- `export` 输出 `.sql` 文本（建表、索引、`INSERT` 数据与自增序列），不是 `.db` 二进制；默认写入 `backups/blog-时间戳.sql`，仅结构默认写入 `backups/blog-schema-时间戳.sql`。
- `export` 可在 `http` 运行期间执行；目标文件已存在会报错。
- `import` 只接受 SQL 文本，会先在临时 SQLite 库中执行并校验完整性/核心表；成功后将当前库备份为 `<DB_PATH>.bak-时间戳` 再替换，并自动补齐默认配置和 RBAC 种子。**导入前请先停止 `http`**。
- 仅表结构 SQL 导入后没有业务数据和管理员，可再执行 `create-admin`。

## 接口与路由约定

- 前端统一通过 `/api/...` 访问后端（如 `/api/login`、`/api/article/list`、`/api/healthz`），Go 在路由前自动剥离 `/api` 前缀，直接访问 `/login`、`/article/list`、`/healthz` 也可用。
- `/`、`/admin`、`/article/:id` 等非 API 路径由嵌入的前端 SPA 接管并回退 `index.html`；缺失的带扩展名静态资源返回 404，未知 `/api/...` 返回 JSON 404。
- 聊天室 WebSocket 使用同源 `/ws`，上传文件使用 `/uploads/...`。
- 普通 JSON 接口返回 `{"code":0,"msg":"...","data":{}}`，`code == 0` 成功；聊天室/赛博斗蛐蛐特殊接口使用真实 HTTP 状态码。

## 配置与备份

- 运行时配置保存在 SQLite `config` 表，由启动时自动补齐默认值；内置配置按分组维护，可在后台修改值，不允许改名或删除。常见分组：`site`、`security`、`account`/`email`/`auth`、`upload`、`article`、`comment`/`ai`、`chat`、`cyber_debate`/`rate_limit`、`legal`。
- 日常备份推荐 `./blog-server export`；同时备份 `uploads/`、`.env` 中的 `DATA_ENCRYPTION_KEY` 与 `JWT_SECRET`。
- 升级流程：`export` 备份 → 根目录运行一键构建脚本 → 停止服务、替换二进制 → 启动，`AutoMigrate` 自动补齐新表/字段。
- 旧版本数据库数据不会自动迁移到 SQLite，需要自行重建或转换后导入。

## 上线提醒

- 聊天室与赛博斗蛐蛐暂无真实身份核验，聊天室仅本地敏感词兜底，未接入第三方内容审核与完整人工复核流程。
- 日志留存、账号注销与数据匿名化、协议文本审核、ICP/公安备案及安全评估等需按适用法规补齐；协议页面中的【】占位内容上线前必须替换。
- 当前服务为单实例设计：WebSocket 连接、登录票据、部分限流与浏览量去重状态在进程内存中，SQLite 为本地单文件，不要同时启动多个 `http` 进程。
- 运行期间不要删除 `data/` 下的 `-wal` / `-shm` 文件；不要用仅表结构 SQL 或旧备份随意覆盖当前数据库。

## 开发校验

```bash
cd server
gofmt -w <修改目录>
go build ./...
go test ./...
go vet ./...
```

完整构建（前端 + 嵌入二进制）在项目根目录执行 `./build.sh` 或 `.\build.ps1`。
