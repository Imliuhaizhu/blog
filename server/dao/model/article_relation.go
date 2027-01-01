package model

import "time"

// 文章关联表名常量。
const (
	TableNameArticleTag  = "article_tag"
	TableNameArticleLike = "article_like"
)

// ArticleTag 文章-标签关联表：(article_id, tag_id) 联合主键，保证同一篇文章不会重复关联同一标签。
type ArticleTag struct {
	ArticleID int64 `gorm:"column:article_id;type:bigint unsigned;primaryKey;comment:文章ID" json:"article_id"`
	TagID     int64 `gorm:"column:tag_id;type:bigint unsigned;primaryKey;index:idx_tag_id;comment:标签ID" json:"tag_id"`
}

// TableName ArticleTag's table name
func (*ArticleTag) TableName() string { return TableNameArticleTag }

// ArticleLike 文章点赞表：(article_id, user_id) 联合主键，保证同一用户对同一文章最多一条点赞记录。
type ArticleLike struct {
	ArticleID int64     `gorm:"column:article_id;type:bigint unsigned;primaryKey;comment:文章ID" json:"article_id"`
	UserID    int64     `gorm:"column:user_id;type:bigint unsigned;primaryKey;index:idx_user_id;comment:点赞用户ID" json:"user_id"`
	CreatedAt time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:点赞时间" json:"created_at"`
}

// TableName ArticleLike's table name
func (*ArticleLike) TableName() string { return TableNameArticleLike }
