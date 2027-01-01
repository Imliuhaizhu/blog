package dao

import (
	"blog/dao/model"
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openTestDB(t *testing.T, path string) {
	t.Helper()
	if err := Open(path); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := Migrate(); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	// 幂等执行一次迁移，确保启动时的 AutoMigrate 不会因索引/表已存在而失败。
	if err := Migrate(); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
}

func readSQLFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read SQL file error = %v", err)
	}
	if bytes.HasPrefix(raw, sqliteHeader) {
		t.Fatalf("export file %s should be SQL text, got SQLite binary", path)
	}
	return string(raw)
}

func TestExportImportDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data", "blog.db")
	openTestDB(t, dbPath)

	if err := Db.Create(&model.Category{Name: "技术"}).Error; err != nil {
		t.Fatalf("create category error = %v", err)
	}
	if err := Db.Create(&model.Article{CategoryID: 1, UserID: 1, Title: "标题", Content: "正文", Status: 1}).Error; err != nil {
		t.Fatalf("create article error = %v", err)
	}
	if err := Db.Create(&model.Config{Name: "site.title", Value: "测试站点", GroupName: "site"}).Error; err != nil {
		t.Fatalf("create config error = %v", err)
	}

	exportPath := filepath.Join(dir, "out", "snapshot.sql")
	gotPath, err := ExportDatabase(dbPath, exportPath)
	if err != nil {
		t.Fatalf("ExportDatabase() error = %v", err)
	}
	if gotPath != exportPath {
		t.Fatalf("ExportDatabase() path = %q, want %q", gotPath, exportPath)
	}
	sqlText := readSQLFile(t, exportPath)
	for _, want := range []string{"CREATE TABLE", "CREATE INDEX", "INSERT INTO", "测试站点", "BEGIN TRANSACTION;", "COMMIT;"} {
		if !strings.Contains(sqlText, want) {
			t.Fatalf("exported SQL missing %q", want)
		}
	}
	if _, err := ExportDatabase(dbPath, exportPath); err == nil {
		t.Fatal("exporting to an existing file should fail")
	}

	// 导出后再写入一条分类，随后导入 SQL 应恢复到导出时的状态。
	if err := Db.Create(&model.Category{Name: "导出后新增"}).Error; err != nil {
		t.Fatalf("create second category error = %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	target, backup, err := ImportDatabase(dbPath, exportPath)
	if err != nil {
		t.Fatalf("ImportDatabase() error = %v", err)
	}
	if target != dbPath {
		t.Fatalf("ImportDatabase() target = %q, want %q", target, dbPath)
	}
	if backup == "" {
		t.Fatal("ImportDatabase() should backup existing database")
	}
	if err := ValidateSQLiteFile(backup); err != nil {
		t.Fatalf("backup file invalid: %v", err)
	}
	if _, err := os.Stat(dbPath + "-wal"); err == nil {
		t.Fatal("import should remove stale wal file")
	}

	openTestDB(t, dbPath)
	var categories int64
	if err := Db.Model(&model.Category{}).Count(&categories).Error; err != nil {
		t.Fatalf("count categories error = %v", err)
	}
	if categories != 1 {
		t.Fatalf("category count after import = %d, want 1", categories)
	}
	var cfg model.Config
	if err := Db.Where("name = ?", "site.title").First(&cfg).Error; err != nil {
		t.Fatalf("query imported config error = %v", err)
	}
	if cfg.Value != "测试站点" {
		t.Fatalf("imported config value = %q, want 测试站点", cfg.Value)
	}
	if err := Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	backupDB, err := sql.Open("sqlite", plainSQLiteDSN(backup))
	if err != nil {
		t.Fatalf("open backup error = %v", err)
	}
	defer backupDB.Close()
	var backupCategories int64
	if err := backupDB.QueryRow("SELECT COUNT(*) FROM category").Scan(&backupCategories); err != nil {
		t.Fatalf("count backup categories error = %v", err)
	}
	if backupCategories != 2 {
		t.Fatalf("backup category count = %d, want 2", backupCategories)
	}
}

func TestExportImportPreservesSpecialValues(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "special.db")
	openTestDB(t, dbPath)

	title := `标题 '单引号' ; 分号 "双引号" ` + "`反引号`"
	content := "第一行 'quoted' ; -- 不是注释\n第二行 /* 也不是块注释 */ 结束"
	created := model.Article{CategoryID: 1, UserID: 1, Title: title, Content: content, Status: 1}
	if err := Db.Create(&created).Error; err != nil {
		t.Fatalf("create article error = %v", err)
	}
	// 重新读取一次，拿到数据库/驱动实际存储并解析后的时间，作为时间字段往返基准。
	var before model.Article
	if err := Db.First(&before, created.ID).Error; err != nil {
		t.Fatalf("reload article error = %v", err)
	}
	exportPath := filepath.Join(dir, "special.sql")
	if _, err := ExportDatabase(dbPath, exportPath); err != nil {
		t.Fatalf("ExportDatabase() error = %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, _, err := ImportDatabase(dbPath, exportPath); err != nil {
		t.Fatalf("ImportDatabase() error = %v", err)
	}
	openTestDB(t, dbPath)
	defer Close()
	var after model.Article
	if err := Db.First(&after, before.ID).Error; err != nil {
		t.Fatalf("query imported article error = %v", err)
	}
	if after.Title != title || after.Content != content {
		t.Fatalf("special values mismatch:\ntitle=%q\ncontent=%q", after.Title, after.Content)
	}
	if !after.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("created_at mismatch: after=%s before=%s", after.CreatedAt, before.CreatedAt)
	}
}

func TestImportDatabaseIntoEmptyPath(t *testing.T) {
	dir := t.TempDir()
	sourceDB := filepath.Join(dir, "source.db")
	openTestDB(t, sourceDB)
	if err := Db.Create(&model.Tag{Name: "Go"}).Error; err != nil {
		t.Fatalf("create tag error = %v", err)
	}
	snapshot := filepath.Join(dir, "snapshot.sql")
	if _, err := ExportDatabase(sourceDB, snapshot); err != nil {
		t.Fatalf("ExportDatabase() error = %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	targetPath := filepath.Join(dir, "new", "blog.db")
	target, backup, err := ImportDatabase(targetPath, snapshot)
	if err != nil {
		t.Fatalf("ImportDatabase() error = %v", err)
	}
	if target != targetPath || backup != "" {
		t.Fatalf("ImportDatabase() = (%q, %q), want (%q, empty)", target, backup, targetPath)
	}
	openTestDB(t, targetPath)
	var tags int64
	if err := Db.Model(&model.Tag{}).Count(&tags).Error; err != nil {
		t.Fatalf("count tags error = %v", err)
	}
	if tags != 1 {
		t.Fatalf("tag count = %d, want 1", tags)
	}
	_ = Close()
}

func TestExportSchemaOnly(t *testing.T) {
	dir := t.TempDir()
	schemaPath := filepath.Join(dir, "schema", "schema.sql")
	got, err := ExportSchemaOnly(schemaPath)
	if err != nil {
		t.Fatalf("ExportSchemaOnly() error = %v", err)
	}
	if got != schemaPath {
		t.Fatalf("ExportSchemaOnly() path = %q, want %q", got, schemaPath)
	}
	sqlText := readSQLFile(t, schemaPath)
	if !strings.Contains(sqlText, "CREATE TABLE") || !strings.Contains(sqlText, "CREATE INDEX") {
		t.Fatal("schema-only SQL should contain CREATE TABLE and CREATE INDEX")
	}
	if strings.Contains(sqlText, "INSERT INTO") {
		t.Fatal("schema-only SQL should not contain any INSERT statements")
	}
	if _, err := ExportSchemaOnly(schemaPath); err == nil {
		t.Fatal("schema-only export to an existing file should fail")
	}

	// 仅表结构 SQL 可以导入空白路径，随后 AutoMigrate/种子初始化正常执行。
	targetPath := filepath.Join(dir, "fresh", "blog.db")
	target, backup, err := ImportDatabase(targetPath, schemaPath)
	if err != nil {
		t.Fatalf("ImportDatabase(schema) error = %v", err)
	}
	if target != targetPath || backup != "" {
		t.Fatalf("ImportDatabase(schema) = (%q, %q), want (%q, empty)", target, backup, targetPath)
	}
	openTestDB(t, targetPath)
	var tableCount, configCount, userCount int64
	if err := Db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'").Scan(&tableCount).Error; err != nil {
		t.Fatalf("count tables error = %v", err)
	}
	if tableCount != 20 {
		t.Fatalf("schema table count = %d, want 20", tableCount)
	}
	if err := Db.Model(&model.Config{}).Count(&configCount).Error; err != nil {
		t.Fatalf("count configs error = %v", err)
	}
	if err := Db.Model(&model.User{}).Count(&userCount).Error; err != nil {
		t.Fatalf("count users error = %v", err)
	}
	if configCount != 0 || userCount != 0 {
		t.Fatalf("schema-only import should have no data, configs=%d users=%d", configCount, userCount)
	}
	_ = Close()
}

func TestExportImportValidation(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "blog.db")
	if _, err := ExportDatabase(dbPath, filepath.Join(dir, "out.sql")); err == nil {
		t.Fatal("exporting a missing database should fail")
	}

	openTestDB(t, dbPath)
	if _, err := ExportDatabase(dbPath, dbPath); err == nil {
		t.Fatal("exporting onto the current database should fail")
	}
	validExport := filepath.Join(dir, "valid.sql")
	if _, err := ExportDatabase(dbPath, validExport); err != nil {
		t.Fatalf("ExportDatabase() error = %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	badSQL := filepath.Join(dir, "bad.sql")
	if err := os.WriteFile(badSQL, []byte("THIS IS NOT VALID SQL;"), 0o600); err != nil {
		t.Fatalf("write bad SQL error = %v", err)
	}
	if _, _, err := ImportDatabase(dbPath, badSQL); err == nil {
		t.Fatal("importing invalid SQL should fail")
	}
	if _, _, err := ImportDatabase(dbPath, dbPath); err == nil {
		t.Fatal("importing the SQLite database file should fail")
	}

	target := filepath.Join(dir, "other.db")
	if _, _, err := ImportDatabase(target, badSQL); err == nil {
		t.Fatal("importing invalid SQL into an empty path should fail")
	}
	openTestDB(t, target)
	if err := Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, backup, err := ImportDatabase(target, validExport); err != nil {
		t.Fatalf("importing valid SQL error = %v", err)
	} else if backup == "" {
		t.Fatal("importing over an initialized database should create a backup")
	}
	_ = Close()
}

func TestSplitSQLStatements(t *testing.T) {
	script := "\uFEFF-- 头部注释; 不应切分\n" +
		"SELECT 'a;b' AS `value`; -- 行尾注释\n" +
		"INSERT INTO \"t;x\" (\"c\") VALUES ('it''s; ok');\n" +
		"/* 块注释; */ SELECT [a;b] FROM t;\n" +
		"SELECT 1"
	statements, err := splitSQLStatements(script)
	if err != nil {
		t.Fatalf("splitSQLStatements() error = %v", err)
	}
	if len(statements) != 4 {
		t.Fatalf("statement count = %d, want 4: %#v", len(statements), statements)
	}
	if statements[0] != "SELECT 'a;b' AS `value`" {
		t.Fatalf("statement[0] = %q", statements[0])
	}
	if statements[1] != `INSERT INTO "t;x" ("c") VALUES ('it''s; ok')` {
		t.Fatalf("statement[1] = %q", statements[1])
	}
	if !strings.Contains(statements[2], "SELECT [a;b] FROM t") {
		t.Fatalf("statement[2] = %q", statements[2])
	}
	if statements[3] != "SELECT 1" {
		t.Fatalf("statement[3] = %q", statements[3])
	}
	if _, err := splitSQLStatements("SELECT 'unterminated"); err == nil {
		t.Fatal("unterminated quote should fail")
	}
	if _, err := splitSQLStatements("SELECT 1 /* unterminated"); err == nil {
		t.Fatal("unterminated block comment should fail")
	}
}
