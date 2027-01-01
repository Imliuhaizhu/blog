package chat

import (
	"blog/dao"
	"log"
	"os"
	"testing"
)

// TestMain 为聊天室测试初始化内存 SQLite，Hub 集成测试需要查询历史消息与默认配置。
func TestMain(m *testing.M) {
	if err := dao.Open(":memory:"); err != nil {
		log.Printf("初始化测试数据库失败: %v", err)
		os.Exit(1)
	}
	if err := dao.Migrate(); err != nil {
		log.Printf("迁移测试数据库失败: %v", err)
		os.Exit(1)
	}
	if err := EnsureDefaults(); err != nil {
		log.Printf("初始化聊天室默认配置失败: %v", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = dao.Close()
	os.Exit(code)
}
