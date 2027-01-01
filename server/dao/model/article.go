package model

import (
	"time"
)

const TableNameArticle = "article"

// Article 文章表：只保存文章元数据与正文；作者展示名按 user_id 关联 user 表读取，
// 标签与点赞分别由关联表 article_tag、article_like 维护。
type Article struct {
	ID         int64     `gorm:"column:id;primaryKey;autoIncrement:true;comment:主键ID" json:"id"`                      // 主键ID
	CategoryID int64     `gorm:"column:category_id;not null;comment:所属分类ID，关联 category.id" json:"category_id"`        // 所属分类ID，关联 category.id
	UserID     int64     `gorm:"column:user_id;not null;default:1;comment:作者用户ID，关联 user.id" json:"user_id"`          // 作者用户ID，关联 user.id
	CreatedAt  time.Time `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP;comment:创建时间" json:"created_at"` // 创建时间
	Title      string    `gorm:"column:title;not null;comment:文章标题" json:"title"`                                     // 文章标题
	Content    string    `gorm:"column:content;not null;comment:文章正文（Markdown 或富文本 HTML）" json:"content"`             // 文章正文（Markdown 或富文本 HTML）
	Status     int8      `gorm:"column:status;not null;comment:文章状态：0 草稿，1 已发布" json:"status"`                        // 文章状态：0 草稿，1 已发布
	ViewCount  int32     `gorm:"column:view_count;not null;comment:累计浏览次数（同一访客窗口期内去重累加）" json:"view_count"`           // 累计浏览次数（同一访客窗口期内去重累加）
}

// TableName Article's table name
func (*Article) TableName() string {
	return TableNameArticle
}
