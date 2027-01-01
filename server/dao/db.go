// Package dao 提供整个进程共用的 SQLite 连接对象、表迁移与备份能力。
package dao

import (
	"blog/config"
	"blog/dao/model"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Db 整个进程全局唯一的数据库连接对象，由 Open 初始化，所有业务查询都通过它执行。
var Db *gorm.DB

// Open 打开 SQLite 数据库并赋值给 Db；普通文件路径会按需创建父目录。
// DSN 固定启用 WAL、外键校验、写事务立即加锁与 sqlite 时间格式，兼顾并发读写与时间比较。
func Open(path string) error {
	resolved, err := resolveDBPath(path)
	if err != nil {
		return err
	}
	isMemory := isMemoryPath(resolved)
	if !isMemory {
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			return fmt.Errorf("创建数据库目录失败: %w", err)
		}
	}
	if Db != nil {
		_ = Close()
	}

	dsn := buildSQLiteDSN(resolved, !isMemory, false)
	d, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(dbLogLevel()),
	})
	if err != nil {
		return fmt.Errorf("打开 SQLite 数据库失败: %w", err)
	}
	sqlDB, err := d.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}
	if isMemory {
		// 内存库每个连接互不相通，限制为单连接保证测试/临时使用一致。
		sqlDB.SetMaxOpenConns(1)
	} else {
		sqlDB.SetMaxOpenConns(10)
		sqlDB.SetMaxIdleConns(10)
	}
	Db = d
	InvalidateConfigCache()
	return nil
}

// Close 关闭全局数据库连接并清空 Db。
func Close() error {
	if Db == nil {
		return nil
	}
	sqlDB, err := Db.DB()
	Db = nil
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Migrate 创建或补齐全部业务表，SQLite 新环境无需手工执行建表 SQL。
func Migrate() error {
	return migrateDB(Db)
}

func migrateDB(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("数据库尚未初始化")
	}
	return db.AutoMigrate(
		&model.User{},
		&model.UserAuthState{},
		&model.UserIdentity{},
		&model.UserRole{},
		&model.UserPinnedArticle{},
		&model.Article{},
		&model.Category{},
		&model.Tag{},
		&model.ArticleTag{},
		&model.ArticleLike{},
		&model.Config{},
		&model.Comment{},
		&model.CommentReviewLog{},
		&model.ChatMessage{},
		&model.ChatReport{},
		&model.EmailCode{},
		&model.CyberDebate{},
		&model.Role{},
		&model.Permission{},
		&model.AuditLog{},
	)
}

// writeSchemaDatabase 在 path 新建一个只包含表结构、不含任何数据的 SQLite 文件。
// 使用普通日志模式而非 WAL，关闭连接后即可得到单个独立的 .db 文件。
func writeSchemaDatabase(path string) error {
	d, err := gorm.Open(sqlite.Open(buildSQLiteDSN(path, false, false)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return err
	}
	if err := migrateDB(d); err != nil {
		if sqlDB, dbErr := d.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
		return err
	}
	sqlDB, err := d.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// resolveDBPath 规范化数据库路径：相对路径转为绝对路径，特殊 DSN（:memory: / file:）保持原样。
func resolveDBPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = config.DefaultDBPath
	}
	if isMemoryPath(path) || strings.HasPrefix(path, "file:") {
		return path, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("解析数据库路径失败: %w", err)
	}
	return abs, nil
}

func isMemoryPath(path string) bool {
	return path == ":memory:" || strings.Contains(path, "mode=memory")
}

// buildSQLiteDSN 拼接 SQLite 连接参数；每个新连接都会执行一遍 PRAGMA。
func buildSQLiteDSN(path string, wal bool, queryOnly bool) string {
	params := []string{
		"_pragma=busy_timeout(10000)",
		"_pragma=foreign_keys(1)",
		"_txlock=immediate",
		"_time_format=sqlite",
	}
	if wal {
		params = append([]string{
			"_pragma=journal_mode(WAL)",
			"_pragma=synchronous(NORMAL)",
		}, params...)
	}
	if queryOnly {
		params = append(params, "_pragma=query_only(1)")
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + strings.Join(params, "&")
}

// dbLogLevel 根据 DB_LOG_LEVEL 选择日志级别，默认 warn，避免生产环境输出全部 SQL 与参数。
func dbLogLevel() logger.LogLevel {
	switch config.GetDBLogLevel() {
	case "silent":
		return logger.Silent
	case "error":
		return logger.Error
	case "info":
		return logger.Info
	default:
		return logger.Warn
	}
}
