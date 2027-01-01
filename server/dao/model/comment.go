package model

import "time"

const (
	TableNameComment          = "comment"
	TableNameCommentReviewLog = "comment_review_log"
)

const (
	CommentStatusPending   int8 = 0
	CommentStatusPublished int8 = 1
	CommentStatusRejected  int8 = 2
)

const (
	CommentAIStatusPending  int8 = 0
	CommentAIStatusReviewed int8 = 1
	CommentAIStatusDoubtful int8 = 2
	CommentAIStatusFailed   int8 = 3
)

// 评论审核日志来源。
const (
	CommentReviewSourceAI     = "ai"
	CommentReviewSourceRule   = "rule"
	CommentReviewSourceQuota  = "quota"
	CommentReviewSourceManual = "manual"
	CommentReviewSourceSystem = "system"
)

// 评论审核日志结论。
const (
	CommentReviewDecisionPass      = "pass"
	CommentReviewDecisionReject    = "reject"
	CommentReviewDecisionDoubt     = "doubt"
	CommentReviewDecisionFailed    = "failed"
	CommentReviewDecisionPublished = "published"
	CommentReviewDecisionRejected  = "rejected"
	CommentReviewDecisionReReview  = "re_review"
)

// Comment 文章评论表，一条记录对应某位用户对某篇文章的一条评论，并保存当前审核状态与最近一次审核理由；
// 每次审核动作的明细见 comment_review_log 表。
type Comment struct {
	ID           int64      `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement:true;comment:主键ID" json:"id"`
	ArticleID    int64      `gorm:"column:article_id;type:bigint unsigned;not null;index:idx_article_id;comment:文章ID" json:"article_id"`
	UserID       int64      `gorm:"column:user_id;type:bigint unsigned;not null;index:idx_user_id;comment:评论用户ID" json:"user_id"`
	Content      string     `gorm:"column:content;type:varchar(500);not null;comment:评论内容" json:"content"`
	Status       int8       `gorm:"column:status;type:tinyint;not null;default:0;index:idx_status;comment:评论状态：0待审 1已发布 2已驳回" json:"status"`
	AIStatus     int8       `gorm:"column:ai_status;type:tinyint;not null;default:0;index:idx_ai_status;comment:AI审阅状态：0待审阅 1已审阅 2审阅存疑 3审阅失败" json:"ai_status"`
	AIReason     string     `gorm:"column:ai_reason;type:varchar(500);not null;default:'';comment:最近一次审核理由（AI 或人工）" json:"ai_reason"`
	AIReviewedAt *time.Time `gorm:"column:ai_reviewed_at;type:datetime;comment:最近一次审核完成时间" json:"ai_reviewed_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:创建时间" json:"created_at"`
}

// TableName Comment's table name
func (*Comment) TableName() string {
	return TableNameComment
}

// CommentReviewLog 评论审核日志表：每次 AI 调用、规则预检、额度拦截或人工审核各记一条，保留完整历史。
type CommentReviewLog struct {
	ID               int64     `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement:true;comment:日志ID" json:"id"`
	CommentID        int64     `gorm:"column:comment_id;type:bigint unsigned;not null;index:idx_comment_created,priority:1;comment:评论ID" json:"comment_id"`
	Source           string    `gorm:"column:source;type:varchar(16);not null;index:idx_created_source,priority:2;comment:来源：ai/rule/quota/manual/system" json:"source"`
	ReviewerID       *int64    `gorm:"column:reviewer_id;type:bigint;comment:人工操作的管理员ID，非人工为 NULL" json:"reviewer_id"`
	Model            string    `gorm:"column:model;type:varchar(64);not null;default:'';comment:AI 模型名" json:"model"`
	Decision         string    `gorm:"column:decision;type:varchar(16);not null;default:'';comment:结论：pass/reject/doubt/failed/published/rejected/re_review" json:"decision"`
	ResultStatus     int8      `gorm:"column:result_status;type:tinyint;not null;default:0;comment:本次操作后的评论审核状态（ai_status）" json:"result_status"`
	Reason           string    `gorm:"column:reason;type:varchar(500);not null;default:'';comment:AI 理由或人工审核理由" json:"reason"`
	Success          bool      `gorm:"column:success;type:tinyint(1);not null;default:0;comment:AI 调用是否成功" json:"success"`
	Error            string    `gorm:"column:error;type:varchar(500);not null;default:'';comment:AI 调用失败原因" json:"error"`
	LatencyMs        int32     `gorm:"column:latency_ms;type:int;not null;default:0;comment:AI 调用耗时(毫秒)" json:"latency_ms"`
	PromptTokens     int32     `gorm:"column:prompt_tokens;type:int;not null;default:0;comment:输入 token 数" json:"prompt_tokens"`
	CompletionTokens int32     `gorm:"column:completion_tokens;type:int;not null;default:0;comment:输出 token 数" json:"completion_tokens"`
	CreatedAt        time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;index:idx_created_source,priority:1;comment:审阅时间" json:"created_at"`
}

// TableName CommentReviewLog's table name
func (*CommentReviewLog) TableName() string {
	return TableNameCommentReviewLog
}
