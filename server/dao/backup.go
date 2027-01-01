package dao

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

var sqliteHeader = []byte("SQLite format 3\x00")

var requiredSQLiteTables = []string{"user", "article", "category", "tag", "config"}

// ValidateSQLiteFile 校验文件是结构完整的 SQLite 数据库，并且包含博客系统的五张核心表。
func ValidateSQLiteFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("解析文件路径失败: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("文件不存在：%s", abs)
		}
		return fmt.Errorf("读取文件信息失败: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("路径是目录而不是数据库文件：%s", abs)
	}
	if info.Size() < int64(len(sqliteHeader)) {
		return fmt.Errorf("文件不是有效的 SQLite 数据库：%s", abs)
	}
	file, err := os.Open(abs)
	if err != nil {
		return fmt.Errorf("打开文件失败: %w", err)
	}
	header := make([]byte, len(sqliteHeader))
	_, readErr := io.ReadFull(file, header)
	_ = file.Close()
	if readErr != nil || !bytes.Equal(header, sqliteHeader) {
		return fmt.Errorf("文件不是有效的 SQLite 数据库：%s", abs)
	}

	db, err := sql.Open("sqlite", buildSQLiteDSN(abs, false, true))
	if err != nil {
		return fmt.Errorf("打开 SQLite 数据库失败: %w", err)
	}
	defer db.Close()

	var check string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil {
		return fmt.Errorf("数据库完整性检查失败: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(check), "ok") {
		return fmt.Errorf("数据库完整性检查未通过：%s", check)
	}

	rows, err := db.Query(
		"SELECT name FROM sqlite_master WHERE type = 'table' AND name IN (?, ?, ?, ?, ?)",
		requiredSQLiteTables[0], requiredSQLiteTables[1], requiredSQLiteTables[2],
		requiredSQLiteTables[3], requiredSQLiteTables[4],
	)
	if err != nil {
		return fmt.Errorf("读取数据表清单失败: %w", err)
	}
	defer rows.Close()
	found := make(map[string]bool, len(requiredSQLiteTables))
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("读取数据表清单失败: %w", err)
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("读取数据表清单失败: %w", err)
	}
	missing := make([]string, 0, len(requiredSQLiteTables))
	for _, name := range requiredSQLiteTables {
		if !found[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少必要数据表：%s", strings.Join(missing, "、"))
	}
	return nil
}

// ExportDatabase 把 dbPath 对应的 SQLite 数据库导出为 SQL 文本文件（表结构 + 全部数据）。
// 在单个只读事务中读取，保证快照一致性，可在 http 服务运行期间执行；目标文件已存在时报错。
func ExportDatabase(dbPath, outPath string) (string, error) {
	dbAbs, err := resolveExistingDBFile(dbPath)
	if err != nil {
		return "", err
	}
	outAbs, err := prepareExportOutput(outPath, dbAbs)
	if err != nil {
		return "", err
	}
	if err := ValidateSQLiteFile(dbAbs); err != nil {
		return "", fmt.Errorf("当前数据库无效：%w", err)
	}
	script, err := dumpDatabaseSQL(dbAbs, false)
	if err != nil {
		return "", fmt.Errorf("导出 SQL 失败：%w", err)
	}
	if err := writeTextFileAtomic(outAbs, script); err != nil {
		return "", fmt.Errorf("保存导出文件失败：%w", err)
	}
	return outAbs, nil
}

// ExportSchemaOnly 按当前代码模型生成一份只包含表结构、不含任何数据的 SQL 文本文件。
// 该操作不读取现有数据库，因此数据库尚未创建时也可以执行；导入后由 http/import 补齐默认配置与种子。
func ExportSchemaOnly(outPath string) (string, error) {
	outAbs, err := prepareExportOutput(outPath, "")
	if err != nil {
		return "", err
	}
	tmpDir, err := os.MkdirTemp("", "blog-schema-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败：%w", err)
	}
	defer os.RemoveAll(tmpDir)
	schemaDB := filepath.Join(tmpDir, "schema.db")
	if err := writeSchemaDatabase(schemaDB); err != nil {
		return "", fmt.Errorf("生成表结构失败：%w", err)
	}
	removeSQLiteSidecars(schemaDB)
	script, err := dumpDatabaseSQL(schemaDB, true)
	if err != nil {
		return "", fmt.Errorf("导出表结构 SQL 失败：%w", err)
	}
	if err := writeTextFileAtomic(outAbs, script); err != nil {
		return "", fmt.Errorf("保存表结构文件失败：%w", err)
	}
	return outAbs, nil
}

// ImportDatabase 执行 srcPath 处的 SQL 文件生成全新 SQLite 数据库，并替换当前数据库文件。
// 返回目标路径和旧库备份路径；执行前应先停止 http 服务，避免运行中的进程继续读写旧文件。
func ImportDatabase(dbPath, srcPath string) (string, string, error) {
	targetAbs, err := resolveDBPath(dbPath)
	if err != nil {
		return "", "", err
	}
	if isMemoryPath(targetAbs) || strings.HasPrefix(targetAbs, "file:") {
		return "", "", fmt.Errorf("导入命令要求 DB_PATH 是本地文件路径")
	}
	srcAbs, err := validateImportSQLFile(srcPath)
	if err != nil {
		return "", "", err
	}
	if samePath(targetAbs, srcAbs) {
		return "", "", fmt.Errorf("导入文件不能与当前数据库文件相同")
	}
	if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
		return "", "", fmt.Errorf("创建数据库目录失败: %w", err)
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(targetAbs), "."+filepath.Base(targetAbs)+".import-*.db")
	if err != nil {
		return "", "", fmt.Errorf("创建导入临时文件失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", "", fmt.Errorf("创建导入临时文件失败: %w", err)
	}
	keepTmp := false
	cleanup := func() {
		if !keepTmp {
			_ = os.Remove(tmpPath)
			removeSQLiteSidecars(tmpPath)
		}
	}
	defer cleanup()

	if err := executeSQLFile(tmpPath, srcAbs); err != nil {
		return "", "", err
	}
	removeSQLiteSidecars(tmpPath)
	if err := ValidateSQLiteFile(tmpPath); err != nil {
		return "", "", fmt.Errorf("导入 SQL 生成的数据结构无效：%w", err)
	}

	backupPath := ""
	if _, statErr := os.Stat(targetAbs); statErr == nil {
		backupPath = uniqueBackupPath(targetAbs)
		if err := backupExistingDatabase(targetAbs, backupPath); err != nil {
			return "", "", err
		}
		if err := os.Remove(targetAbs); err != nil {
			return "", backupPath, fmt.Errorf("替换数据库失败（请确认已停止 http 服务）: %w", err)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", "", fmt.Errorf("检查当前数据库失败: %w", statErr)
	}
	// 旧的 WAL/SHM 文件不能与新数据库混用，否则可能读到或重放旧日志。
	removeSQLiteSidecars(targetAbs)

	if err := os.Rename(tmpPath, targetAbs); err != nil {
		if backupPath != "" {
			_ = copyFileExact(backupPath, targetAbs)
		}
		return "", backupPath, fmt.Errorf("写入导入数据库失败: %w", err)
	}
	keepTmp = true
	return targetAbs, backupPath, nil
}

// prepareExportOutput 校验导出路径并创建父目录；forbiddenPath 非空时禁止与源数据库同路径。
func prepareExportOutput(outPath, forbiddenPath string) (string, error) {
	if strings.TrimSpace(outPath) == "" {
		return "", fmt.Errorf("请指定导出文件路径")
	}
	outAbs, err := resolveDBPath(outPath)
	if err != nil {
		return "", err
	}
	if isMemoryPath(outAbs) || strings.HasPrefix(outAbs, "file:") {
		return "", fmt.Errorf("导出路径必须是本地文件路径")
	}
	if forbiddenPath != "" && samePath(forbiddenPath, outAbs) {
		return "", fmt.Errorf("导出文件不能与当前数据库文件相同")
	}
	if _, err := os.Stat(outAbs); err == nil {
		return "", fmt.Errorf("导出文件已存在：%s", outAbs)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("检查导出文件失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outAbs), 0o755); err != nil {
		return "", fmt.Errorf("创建导出目录失败: %w", err)
	}
	return outAbs, nil
}

// writeTextFileAtomic 先写入同目录临时文件并刷新到磁盘，再重命名到目标路径。
func writeTextFileAtomic(outAbs, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(outAbs), "."+filepath.Base(outAbs)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.WriteString(content); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, outAbs); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// dumpDatabaseSQL 从 SQLite 数据库生成可执行的 SQL 脚本；schemaOnly=true 时不输出任何数据。
func dumpDatabaseSQL(dbAbs string, schemaOnly bool) (string, error) {
	db, err := sql.Open("sqlite", plainSQLiteDSN(dbAbs)+"&_pragma=query_only(1)")
	if err != nil {
		return "", fmt.Errorf("打开源数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		_ = db.Close()
		return "", fmt.Errorf("开启只读事务失败: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
		_ = db.Close()
	}()

	schemaRows, err := tx.Query(`SELECT sql FROM sqlite_master
		WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%'
		ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 WHEN 'trigger' THEN 2 WHEN 'view' THEN 3 ELSE 4 END, rowid`)
	if err != nil {
		return "", fmt.Errorf("读取表结构失败: %w", err)
	}
	schemaStatements := make([]string, 0, 64)
	for schemaRows.Next() {
		var stmt string
		if err := schemaRows.Scan(&stmt); err != nil {
			_ = schemaRows.Close()
			return "", fmt.Errorf("读取表结构失败: %w", err)
		}
		if stmt = strings.TrimSpace(stmt); stmt != "" {
			schemaStatements = append(schemaStatements, stmt)
		}
	}
	if err := schemaRows.Err(); err != nil {
		_ = schemaRows.Close()
		return "", fmt.Errorf("读取表结构失败: %w", err)
	}
	_ = schemaRows.Close()
	if len(schemaStatements) == 0 {
		return "", fmt.Errorf("数据库中没有可导出的表结构")
	}

	var b strings.Builder
	b.WriteString("-- Blog SQLite SQL export\n")
	b.WriteString("-- Generated at: " + time.Now().Format(time.RFC3339) + "\n")
	if schemaOnly {
		b.WriteString("-- Mode: schema only (no data)\n")
	} else {
		b.WriteString("-- Mode: schema + data\n")
	}
	b.WriteString("PRAGMA foreign_keys=OFF;\n")
	b.WriteString("BEGIN TRANSACTION;\n\n")
	for _, stmt := range schemaStatements {
		b.WriteString(ensureSQLTerminator(stmt))
		b.WriteString("\n")
	}

	if !schemaOnly {
		tableRows, err := tx.Query(`SELECT name FROM sqlite_master
			WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
		if err != nil {
			return "", fmt.Errorf("读取数据表清单失败: %w", err)
		}
		tables := make([]string, 0, 32)
		for tableRows.Next() {
			var name string
			if err := tableRows.Scan(&name); err != nil {
				_ = tableRows.Close()
				return "", fmt.Errorf("读取数据表清单失败: %w", err)
			}
			tables = append(tables, name)
		}
		if err := tableRows.Err(); err != nil {
			_ = tableRows.Close()
			return "", fmt.Errorf("读取数据表清单失败: %w", err)
		}
		_ = tableRows.Close()

		for _, table := range tables {
			b.WriteString("\n-- Data for table: " + table + "\n")
			if err := dumpTableDataSQL(tx, table, &b); err != nil {
				return "", err
			}
		}
		if err := dumpSequenceSQL(tx, &b); err != nil {
			return "", err
		}
	}

	b.WriteString("\nCOMMIT;\n")
	b.WriteString("PRAGMA foreign_keys=ON;\n")
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("结束只读事务失败: %w", err)
	}
	committed = true
	return b.String(), nil
}

func dumpTableDataSQL(tx *sql.Tx, table string, w io.Writer) error {
	rows, err := tx.Query("SELECT * FROM " + quoteSQLiteIdentifier(table))
	if err != nil {
		return fmt.Errorf("读取表 %s 数据失败: %w", table, err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("读取表 %s 字段失败: %w", table, err)
	}
	quotedColumns := make([]string, len(columns))
	for i, column := range columns {
		quotedColumns[i] = quoteSQLiteIdentifier(column)
	}
	prefix := "INSERT INTO " + quoteSQLiteIdentifier(table) + " (" + strings.Join(quotedColumns, ", ") + ") VALUES ("
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return fmt.Errorf("读取表 %s 数据失败: %w", table, err)
		}
		literals := make([]string, len(values))
		for i, value := range values {
			literal, err := sqliteValueLiteral(value)
			if err != nil {
				return fmt.Errorf("表 %s 字段 %s 无法导出: %w", table, columns[i], err)
			}
			literals[i] = literal
		}
		if _, err := fmt.Fprintf(w, "%s%s);\n", prefix, strings.Join(literals, ", ")); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("读取表 %s 数据失败: %w", table, err)
	}
	return nil
}

func dumpSequenceSQL(tx *sql.Tx, w io.Writer) error {
	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'sqlite_sequence'").Scan(&exists); err != nil {
		return fmt.Errorf("检查自增序列失败: %w", err)
	}
	if exists == 0 {
		return nil
	}
	rows, err := tx.Query(`SELECT name, seq FROM sqlite_sequence ORDER BY name`)
	if err != nil {
		return fmt.Errorf("读取自增序列失败: %w", err)
	}
	defer rows.Close()
	lines := make([]string, 0)
	for rows.Next() {
		var name string
		var seq int64
		if err := rows.Scan(&name, &seq); err != nil {
			return fmt.Errorf("读取自增序列失败: %w", err)
		}
		lines = append(lines, fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%s, %d);",
			quoteSQLiteIdentifier("sqlite_sequence"), quoteSQLiteIdentifier("name"), quoteSQLiteIdentifier("seq"),
			sqliteStringLiteral(name), seq))
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("读取自增序列失败: %w", err)
	}
	if len(lines) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(w, "\n-- Auto increment sequence\nDELETE FROM %s;\n", quoteSQLiteIdentifier("sqlite_sequence")); err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

func sqliteValueLiteral(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "NULL", nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case int:
		return strconv.Itoa(v), nil
	case int32:
		return strconv.FormatInt(int64(v), 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", fmt.Errorf("不支持导出 NaN 或 Inf 浮点数")
		}
		return strconv.FormatFloat(v, 'g', -1, 64), nil
	case bool:
		if v {
			return "1", nil
		}
		return "0", nil
	case []byte:
		return "X'" + hex.EncodeToString(v) + "'", nil
	case string:
		return sqliteStringLiteral(v), nil
	case time.Time:
		return sqliteStringLiteral(v.Format("2006-01-02 15:04:05.999999999-07:00")), nil
	default:
		return "", fmt.Errorf("不支持的数据类型 %T", value)
	}
}

func sqliteStringLiteral(s string) string {
	if strings.IndexByte(s, 0) >= 0 {
		return "CAST(X'" + hex.EncodeToString([]byte(s)) + "' AS TEXT)"
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func quoteSQLiteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func ensureSQLTerminator(stmt string) string {
	stmt = strings.TrimSpace(stmt)
	if !strings.HasSuffix(stmt, ";") {
		stmt += ";"
	}
	return stmt
}

// validateImportSQLFile 校验导入文件存在、非空且是 SQL 文本，而不是 SQLite 二进制数据库。
func validateImportSQLFile(srcPath string) (string, error) {
	srcRaw := strings.TrimSpace(srcPath)
	if srcRaw == "" {
		return "", fmt.Errorf("请指定要导入的 SQL 文件")
	}
	srcAbs, err := filepath.Abs(srcRaw)
	if err != nil {
		return "", fmt.Errorf("解析导入文件路径失败: %w", err)
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("导入文件不存在：%s", srcAbs)
		}
		return "", fmt.Errorf("读取导入文件信息失败: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("导入路径是目录而不是 SQL 文件：%s", srcAbs)
	}
	if info.Size() == 0 {
		return "", fmt.Errorf("导入 SQL 文件为空：%s", srcAbs)
	}
	file, err := os.Open(srcAbs)
	if err != nil {
		return "", fmt.Errorf("打开导入文件失败: %w", err)
	}
	header := make([]byte, len(sqliteHeader))
	n, readErr := io.ReadFull(file, header)
	_ = file.Close()
	if readErr == nil && bytes.Equal(header[:n], sqliteHeader) {
		return "", fmt.Errorf("导入文件是 SQLite 数据库文件，不是 SQL 文本：%s", srcAbs)
	}
	return srcAbs, nil
}

// executeSQLFile 在 dbPath 对应的新 SQLite 文件上逐条执行 SQL 文件中的语句。
func executeSQLFile(dbPath, sqlPath string) error {
	raw, err := os.ReadFile(sqlPath)
	if err != nil {
		return fmt.Errorf("读取 SQL 文件失败: %w", err)
	}
	statements, err := splitSQLStatements(string(raw))
	if err != nil {
		return fmt.Errorf("解析 SQL 文件失败: %w", err)
	}
	if len(statements) == 0 {
		return fmt.Errorf("SQL 文件中没有可执行语句")
	}

	db, err := sql.Open("sqlite", plainSQLiteDSN(dbPath))
	if err != nil {
		return fmt.Errorf("打开临时数据库失败: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("连接临时数据库失败: %w", err)
	}
	defer conn.Close()
	for i, stmt := range statements {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("执行第 %d 条 SQL 语句失败: %w", i+1, err)
		}
	}
	return nil
}

// splitSQLStatements 把 SQL 脚本拆成单条语句，正确处理字符串/标识符引号、转义和注释中的分号。
func splitSQLStatements(script string) ([]string, error) {
	script = strings.TrimPrefix(script, "\uFEFF")
	const (
		stateNormal = iota
		stateSingleQuote
		stateDoubleQuote
		stateBacktick
		stateBracket
		stateLineComment
		stateBlockComment
	)
	state := stateNormal
	statements := make([]string, 0, 64)
	var b strings.Builder
	appendStatement := func() {
		if stmt := strings.TrimSpace(b.String()); stmt != "" {
			statements = append(statements, stmt)
		}
		b.Reset()
	}

	for i := 0; i < len(script); {
		c := script[i]
		switch state {
		case stateNormal:
			switch {
			case c == '\'':
				state = stateSingleQuote
				b.WriteByte(c)
				i++
			case c == '"':
				state = stateDoubleQuote
				b.WriteByte(c)
				i++
			case c == '`':
				state = stateBacktick
				b.WriteByte(c)
				i++
			case c == '[':
				state = stateBracket
				b.WriteByte(c)
				i++
			case c == '-' && i+1 < len(script) && script[i+1] == '-':
				state = stateLineComment
				i += 2
			case c == '/' && i+1 < len(script) && script[i+1] == '*':
				state = stateBlockComment
				i += 2
			case c == ';':
				appendStatement()
				i++
			default:
				b.WriteByte(c)
				i++
			}
		case stateSingleQuote:
			b.WriteByte(c)
			if c == '\'' {
				if i+1 < len(script) && script[i+1] == '\'' {
					b.WriteByte('\'')
					i += 2
					continue
				}
				state = stateNormal
			}
			i++
		case stateDoubleQuote:
			b.WriteByte(c)
			if c == '"' {
				if i+1 < len(script) && script[i+1] == '"' {
					b.WriteByte('"')
					i += 2
					continue
				}
				state = stateNormal
			}
			i++
		case stateBacktick:
			b.WriteByte(c)
			if c == '`' {
				if i+1 < len(script) && script[i+1] == '`' {
					b.WriteByte('`')
					i += 2
					continue
				}
				state = stateNormal
			}
			i++
		case stateBracket:
			b.WriteByte(c)
			if c == ']' {
				state = stateNormal
			}
			i++
		case stateLineComment:
			if c == '\n' {
				state = stateNormal
				b.WriteByte('\n')
			}
			i++
		case stateBlockComment:
			if c == '*' && i+1 < len(script) && script[i+1] == '/' {
				state = stateNormal
				b.WriteByte(' ')
				i += 2
				continue
			}
			i++
		}
	}

	switch state {
	case stateSingleQuote, stateDoubleQuote, stateBacktick, stateBracket:
		return nil, fmt.Errorf("SQL 文件存在未闭合的引号")
	case stateBlockComment:
		return nil, fmt.Errorf("SQL 文件存在未闭合的块注释")
	}
	appendStatement()
	return statements, nil
}

func resolveExistingDBFile(dbPath string) (string, error) {
	abs, err := resolveDBPath(dbPath)
	if err != nil {
		return "", err
	}
	if isMemoryPath(abs) || strings.HasPrefix(abs, "file:") {
		return "", fmt.Errorf("导出命令要求 DB_PATH 是本地文件路径")
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("数据库文件不存在：%s", abs)
		}
		return "", fmt.Errorf("检查数据库文件失败: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("数据库路径是目录：%s", abs)
	}
	return abs, nil
}

func exportSQLiteSnapshot(dbAbs, outPath string) error {
	db, err := sql.Open("sqlite", plainSQLiteDSN(dbAbs))
	if err != nil {
		return fmt.Errorf("打开源数据库失败: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return fmt.Errorf("连接源数据库失败: %w", err)
	}
	target := filepath.ToSlash(outPath)
	sqlText := "VACUUM INTO '" + strings.ReplaceAll(target, "'", "''") + "'"
	_, execErr := db.Exec(sqlText)
	closeErr := db.Close()
	if execErr != nil {
		return fmt.Errorf("备份数据库失败: %w", execErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭源数据库失败: %w", closeErr)
	}
	return nil
}

func plainSQLiteDSN(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_pragma=busy_timeout(10000)"
}

func backupExistingDatabase(dbAbs, backupPath string) error {
	if err := ValidateSQLiteFile(dbAbs); err == nil {
		if err := exportSQLiteSnapshot(dbAbs, backupPath); err != nil {
			_ = os.Remove(backupPath)
			return fmt.Errorf("备份当前数据库失败（请确认已停止 http 服务）: %w", err)
		}
		return nil
	}
	// 旧库可能尚未初始化或已损坏，无法做 SQLite 快照时退化为按字节备份，导入失败时仍可还原。
	if err := copyFileExact(dbAbs, backupPath); err != nil {
		_ = os.Remove(backupPath)
		return fmt.Errorf("备份当前数据库失败: %w", err)
	}
	return nil
}

func uniqueBackupPath(targetAbs string) string {
	base := targetAbs + ".bak-" + time.Now().Format("20060102-150405")
	candidate := base
	for i := 1; ; i++ {
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
}

func removeSQLiteSidecars(dbAbs string) {
	_ = os.Remove(dbAbs + "-wal")
	_ = os.Remove(dbAbs + "-shm")
	_ = os.Remove(dbAbs + "-journal")
}

func copyFileExact(srcAbs, dstAbs string) error {
	src, err := os.Open(srcAbs)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(dstAbs, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = dst.Close()
		_ = os.Remove(dstAbs)
	}
	if _, err := io.Copy(dst, src); err != nil {
		cleanup()
		return err
	}
	if err := dst.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(dstAbs)
		return err
	}
	return nil
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}
