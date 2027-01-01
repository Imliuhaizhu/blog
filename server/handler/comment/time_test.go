package comment

import (
	"blog/dao"
	"blog/dao/model"
	"path/filepath"
	"testing"
	"time"
)

// TestCommentCreatedAtSupportsRecentQuery 验证评论时间由应用统一写入，按时间窗口统计不会因时区偏差失效。
func TestCommentCreatedAtSupportsRecentQuery(t *testing.T) {
	if err := dao.Open(filepath.Join(t.TempDir(), "comment.db")); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer dao.Close()
	if err := dao.Migrate(); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := EnsureDefaults(); err != nil {
		t.Fatalf("EnsureDefaults() error = %v", err)
	}

	entry := model.Comment{ArticleID: 1, UserID: 1, Content: "测试评论"}
	if err := dao.Db.Create(&entry).Error; err != nil {
		t.Fatalf("create comment error = %v", err)
	}
	if entry.CreatedAt.IsZero() {
		t.Fatal("CreatedAt should be filled when creating a comment")
	}
	now := time.Now()
	var recent int64
	if err := dao.Db.Model(&model.Comment{}).
		Where("user_id = ? AND created_at >= ?", 1, now.Add(-10*time.Second)).
		Count(&recent).Error; err != nil {
		t.Fatalf("count recent comments error = %v", err)
	}
	if recent != 1 {
		t.Fatalf("recent comment count = %d, want 1", recent)
	}
}
