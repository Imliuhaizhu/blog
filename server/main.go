// Package main 是博客服务端的入口程序，通过子命令提供 HTTP 服务与数据库备份恢复能力。
package main

import (
	"blog/config"
	"blog/dao"
	"blog/dao/model"
	"blog/handler/account"
	"blog/handler/article"
	"blog/handler/chat"
	"blog/handler/comment"
	siteconfig "blog/handler/config"
	"blog/handler/cyberdebate"
	rbacHandler "blog/handler/rbac"
	"blog/middleware"
	"blog/router"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer func() {
		if err := dao.Close(); err != nil {
			log.Printf("关闭数据库连接失败: %v", err)
		}
	}()

	if err := newCommand().Run(ctx, os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

const appVersion = "1.0.0"

// newCommand 构建命令行入口：http 启动服务，export/import 导出导入 SQL，create-admin 创建后台用户。
func newCommand() *cli.Command {
	return &cli.Command{
		Name:        "blog-server",
		Version:     appVersion,
		Usage:       "博客系统服务端",
		Description: "使用 http 启动 HTTP 服务；export/import 导出或导入 SQL 文件；create-admin 创建后台用户（默认超级管理员）。",
		Commands: []*cli.Command{
			{
				Name:      "http",
				Usage:     "启动 HTTP 服务",
				UsageText: "blog-server http",
				Action: func(ctx context.Context, _ *cli.Command) error {
					return runHTTP(ctx)
				},
			},
			{
				Name:      "export",
				Usage:     "导出 SQL 文件（表结构 + 数据，可选仅表结构）",
				UsageText: "blog-server export [-o <文件>] [--schema-only]",
				Description: "默认把当前数据库导出为可执行的 SQLite SQL 文本文件（建表、索引与 INSERT 数据），可在 http 服务运行期间执行。\n" +
					"使用 --schema-only 时只按当前程序模型生成空表结构 SQL（CREATE TABLE / CREATE INDEX），不包含任何数据。\n" +
					"未指定导出路径时，默认写入 backups/blog-时间戳.sql（仅表结构为 backups/blog-schema-时间戳.sql）。",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "导出的 SQL 文件路径；也可直接写在 export 后面的位置参数",
						TakesFile:   true,
						HideDefault: true,
					},
					&cli.BoolFlag{
						Name:    "schema-only",
						Aliases: []string{"s"},
						Usage:   "只导出表结构 SQL（包含表与索引，不含任何数据）",
					},
				},
				Action: runExport,
			},
			{
				Name:      "import",
				Usage:     "从 SQL 文件导入（会覆盖当前数据库）",
				UsageText: "blog-server import -i <文件.sql>",
				Description: "执行指定的 SQL 文件生成全新 SQLite 数据库，再替换当前数据库，并自动备份原有数据库。\n" +
					"导入前请先停止正在运行的 http 命令，避免运行中的进程继续读写旧数据库。",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:      "input",
						Aliases:   []string{"i"},
						Usage:     "要导入的 SQL 文件路径；也可直接写在 import 后面的位置参数",
						TakesFile: true,
					},
				},
				Action: runImport,
			},
			{
				Name:      "create-admin",
				Usage:     "创建后台用户（默认超级管理员）",
				UsageText: "blog-server create-admin [-e <邮箱>] [-p <密码>] [-n <昵称>] [-r <角色>]...",
				Description: "创建一个后台用户并绑定角色。\n" +
					"不传 --role 时默认绑定内置 admin 超级管理员角色；可用 --role/-r 指定一个或多个已启用角色（角色编码或名称，支持逗号分隔或重复传参）。\n" +
					"未通过参数提供的邮箱和密码会以交互方式询问；密码输入时不会回显，且需要再次确认。\n" +
					"建议交互输入密码，避免 --password 留在命令历史中。",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    "email",
						Aliases: []string{"e"},
						Usage:   "用户邮箱（不传则交互输入）",
					},
					&cli.StringFlag{
						Name:        "password",
						Aliases:     []string{"p"},
						Usage:       "密码，6~64 个字符（不传则交互输入）",
						HideDefault: true,
					},
					&cli.StringFlag{
						Name:    "nickname",
						Aliases: []string{"n"},
						Usage:   "昵称，默认“超级管理员”（非管理员角色默认“后台用户”）",
					},
					&cli.StringSliceFlag{
						Name:    "role",
						Aliases: []string{"r"},
						Usage:   "后台角色编码或名称，可逗号分隔或重复指定；不传默认超级管理员 admin",
					},
				},
				Action: runCreateAdmin,
			},
		},
	}
}

// runHTTP 初始化数据库并启动 HTTP 服务，收到退出信号后优雅关闭。
func runHTTP(ctx context.Context) error {
	// 启动前先校验 JWT 密钥，避免空密钥或过短密钥上线。
	if err := config.ValidateJWTConfig(); err != nil {
		return fmt.Errorf("安全配置校验失败: %w", err)
	}
	// 校验站点对外访问地址格式，避免 PUBLIC_BASE_URL 写错导致默认配置回退到本地地址。
	if err := config.ValidatePublicBaseURL(); err != nil {
		return fmt.Errorf("站点地址配置校验失败: %w", err)
	}
	if err := initDatabase(); err != nil {
		return err
	}

	// gin.Default() 会自带两个中间件：Logger（打印访问日志）和 Recovery（捕获 panic 防止进程崩溃）。
	r := gin.Default()
	// 只信任 TRUSTED_PROXIES 配置的代理，未配置时直接使用 TCP 对端地址，
	// 防止客户端伪造 X-Forwarded-For 绕过按 IP 的限流与审计。
	if err := r.SetTrustedProxies(config.GetTrustedProxies()); err != nil {
		return fmt.Errorf("TRUSTED_PROXIES 配置无效: %w", err)
	}
	middleware.InitCORS()

	// 评论审阅 worker 使用可取消的 context，服务关闭时一并停止。
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	comment.Start(workerCtx)

	// 启动聊天室核心服务（Hub 单 goroutine 循环）。
	chat.InitService()

	r.Use(middleware.CORS)
	// 头像等上传文件通过静态路由访问，文件保存在运行目录的 uploads 下。
	r.Static("/uploads", "./uploads")
	// 按功能域注册全部 HTTP 路由
	router.Register(r)
	// 未命中 API 的 GET/HEAD 请求由嵌入的前端 SPA 接管（静态资源、History 路由回退）
	r.NoRoute(serveFrontend)

	c := config.GetServerConfig()
	addr := fmt.Sprintf("%s:%s", c.Host, c.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           apiPrefixMiddleware(r),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("服务启动: http://%s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		cancelWorker()
		cyberdebate.DefaultService().Shutdown()
		return fmt.Errorf("HTTP 服务异常退出: %w", err)
	case <-ctx.Done():
	}

	log.Println("正在关闭服务...")
	cancelWorker()
	cyberdebate.DefaultService().Shutdown()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP 服务关闭异常: %v", err)
	}
	chat.Shutdown(shutdownCtx)
	log.Println("服务已关闭")
	return nil
}

// initDatabase 打开 SQLite 数据库、自动迁移全部表并补齐默认配置与 RBAC 种子数据。
func initDatabase() error {
	if err := dao.Open(config.GetDBPath()); err != nil {
		return err
	}
	if err := dao.Migrate(); err != nil {
		return fmt.Errorf("初始化数据库表结构失败: %w", err)
	}
	log.Printf("SQLite 数据库: %s", config.GetDBPath())

	defaultSteps := []struct {
		name string
		fn   func() error
	}{
		{"恢复赛博斗蛐蛐中断比赛", cyberdebate.RecoverStaleRuns},
		{"初始化评论 AI 审阅默认配置", comment.EnsureAIDefaults},
		{"初始化文章 AI 写作默认配置", article.EnsureAIDefaults},
		{"初始化赛博斗蛐蛐默认配置", cyberdebate.EnsureDefaults},
		{"初始化聊天室默认配置", chat.EnsureDefaults},
		{"初始化评论默认配置", comment.EnsureDefaults},
		{"初始化站点默认配置", siteconfig.EnsureDefaults},
		{"初始化上传默认配置", siteconfig.EnsureUploadDefaults},
		{"初始化限流默认配置", siteconfig.EnsureRateLimitDefaults},
		{"初始化账号默认配置", account.EnsureDefaults},
		{"初始化文章默认配置", siteconfig.EnsureArticleDefaults},
		{"初始化协议内容默认配置", siteconfig.EnsureLegalDefaults},
		{"初始化 RBAC 默认角色与权限目录", rbacHandler.EnsureDefaults},
	}
	for _, step := range defaultSteps {
		if err := step.fn(); err != nil {
			log.Printf("%s失败: %v", step.name, err)
		}
	}
	return nil
}

// runExport 导出当前数据库或仅导出表结构为 SQL 文件；未指定路径时写入 backups/blog-时间戳.sql。
func runExport(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() > 1 {
		return fmt.Errorf("参数过多：只能指定一个导出文件路径")
	}
	output := strings.TrimSpace(cmd.String("output"))
	positional := strings.TrimSpace(cmd.Args().First())
	if output != "" && positional != "" {
		return fmt.Errorf("请只指定一个导出文件路径（--output 或位置参数）")
	}
	if output == "" {
		output = positional
	}
	schemaOnly := cmd.Bool("schema-only")
	if output == "" {
		name := "blog-" + time.Now().Format("20060102-150405") + ".sql"
		if schemaOnly {
			name = "blog-schema-" + time.Now().Format("20060102-150405") + ".sql"
		}
		output = filepath.Join("backups", name)
	}
	if schemaOnly {
		out, err := dao.ExportSchemaOnly(output)
		if err != nil {
			return err
		}
		fmt.Printf("数据库表结构 SQL 导出成功（不含数据）：%s\n", out)
		return nil
	}
	out, err := dao.ExportDatabase(config.GetDBPath(), output)
	if err != nil {
		return err
	}
	fmt.Printf("数据库 SQL 导出成功（表结构 + 数据）：%s\n", out)
	return nil
}

// runImport 导入 SQL 文件，覆盖当前数据库并重建表结构与默认配置。
func runImport(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() > 1 {
		return fmt.Errorf("参数过多：只能指定一个导入文件路径")
	}
	input := strings.TrimSpace(cmd.String("input"))
	positional := strings.TrimSpace(cmd.Args().First())
	if input != "" && positional != "" {
		return fmt.Errorf("请只指定一个导入文件路径（--input 或位置参数）")
	}
	if input == "" {
		input = positional
	}
	if input == "" {
		return fmt.Errorf("请指定要导入的 SQL 文件（使用 -i/--input 或位置参数）")
	}

	target, backup, err := dao.ImportDatabase(config.GetDBPath(), input)
	if err != nil {
		if backup != "" {
			return fmt.Errorf("%w（原数据库已备份到：%s）", err, backup)
		}
		return err
	}
	if err := initDatabase(); err != nil {
		if backup != "" {
			return fmt.Errorf("数据库已替换为 %s，但初始化失败：%w（原数据库备份：%s）", target, err, backup)
		}
		return fmt.Errorf("数据库已替换为 %s，但初始化失败：%w", target, err)
	}
	fmt.Printf("SQL 导入成功，数据库已更新：%s\n", target)
	if backup != "" {
		fmt.Printf("原数据库已备份：%s\n", backup)
	}
	return nil
}

// runCreateAdmin 创建后台用户；不传 --role 时默认创建超级管理员，邮箱和密码可交互输入（密码不回显）。
func runCreateAdmin(_ context.Context, cmd *cli.Command) error {
	email := strings.TrimSpace(cmd.String("email"))
	password := cmd.String("password")
	nickname := strings.TrimSpace(cmd.String("nickname"))
	roleSelectors := cmd.StringSlice("role")
	reader := bufio.NewReader(os.Stdin)

	if email == "" {
		value, err := promptLine(reader, "请输入用户邮箱: ")
		if err != nil {
			return fmt.Errorf("读取邮箱失败: %w", err)
		}
		email = strings.TrimSpace(value)
		if email == "" {
			return fmt.Errorf("邮箱不能为空")
		}
	}
	if password == "" {
		value, err := promptPassword(reader, "请输入密码（至少 6 位）: ")
		if err != nil {
			return fmt.Errorf("读取密码失败: %w", err)
		}
		if value == "" {
			return fmt.Errorf("密码不能为空")
		}
		confirm, err := promptPassword(reader, "请再次输入密码: ")
		if err != nil {
			return fmt.Errorf("读取确认密码失败: %w", err)
		}
		if value != confirm {
			return fmt.Errorf("两次输入的密码不一致")
		}
		password = value
	}

	if err := initDatabase(); err != nil {
		return err
	}
	user, roles, err := account.CreateBackendUser(email, password, nickname, roleSelectors)
	if err != nil {
		return err
	}
	isSuperAdmin := false
	roleNames := make([]string, 0, len(roles))
	for _, role := range roles {
		if role.Code == model.AdminRoleCode {
			isSuperAdmin = true
		}
		roleNames = append(roleNames, role.Name)
	}
	if isSuperAdmin {
		fmt.Printf("超级管理员创建成功：\n")
	} else {
		fmt.Printf("后台用户创建成功：\n")
	}
	fmt.Printf("  账号 ID：%d\n", user.ID)
	fmt.Printf("  邮箱：%s\n", strings.ToLower(strings.TrimSpace(email)))
	fmt.Printf("  昵称：%s\n", user.Nickname)
	fmt.Printf("  角色：%s\n", strings.Join(roleNames, "、"))
	return nil
}

// promptLine 从标准输入读取一行文本（用于邮箱等非敏感输入）。
func promptLine(reader *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	line, err := reader.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// promptPassword 读取密码：终端下隐藏回显，管道输入时按行读取。
func promptPassword(reader *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		data, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	line, err := reader.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
