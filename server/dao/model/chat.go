package model

import "time"

const (
	TableNameChatMessage = "chat_messages"
	TableNameChatReport  = "chat_reports"
)

const (
	ChatMessageStatusDeleted int8 = 0
	ChatMessageStatusNormal  int8 = 1
)

const (
	ChatReportStatusPending   int8 = 0
	ChatReportStatusHandled   int8 = 1
	ChatReportStatusDismissed int8 = 2
)

// ChatMessage 公共聊天室消息表。id 全局递增，兼作断线重连的补发游标。
// 引用消息的昵称与内容以快照形式保存在本行；举报工单见 chat_reports 表。
type ChatMessage struct {
	ID          int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement;index:idx_chat_status_id,priority:2;comment:消息ID" json:"id"`
	UserID      int64     `gorm:"column:user_id;type:bigint;not null;uniqueIndex:uk_chat_user_client,priority:1;comment:发送用户ID" json:"user_id"`
	ClientMsgID *string   `gorm:"column:client_msg_id;type:varchar(64);uniqueIndex:uk_chat_user_client,priority:2;comment:客户端消息ID（重发去重）" json:"client_msg_id,omitempty"`
	Content     string    `gorm:"column:content;type:varchar(500);not null;comment:消息内容（纯文本）" json:"content"`
	Status      int8      `gorm:"column:status;type:tinyint;not null;default:1;index:idx_chat_status_id,priority:1;comment:1正常 0已删除/屏蔽/已撤回" json:"status"`
	ReplyToID   int64     `gorm:"column:reply_to_id;type:bigint;not null;default:0;index:idx_chat_reply_to;comment:引用的消息ID" json:"reply_to_id"`
	ReplyToUser string    `gorm:"column:reply_to_username;type:varchar(64);not null;default:'';comment:被引用消息发送者昵称快照" json:"reply_to_username"`
	ReplyToText string    `gorm:"column:reply_to_content;type:varchar(500);not null;default:'';comment:被引用消息内容快照" json:"reply_to_content"`
	CreatedAt   time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:发送时间" json:"created_at"`
}

func (*ChatMessage) TableName() string {
	return TableNameChatMessage
}

// ChatReport 聊天消息举报工单表：一条记录对应某个用户对某条消息的一次举报，
// (message_id, reporter_id) 唯一键保证同一用户对同一消息只能举报一次。
type ChatReport struct {
	ID         int64      `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement;comment:举报ID" json:"id"`
	MessageID  int64      `gorm:"column:message_id;type:bigint;not null;uniqueIndex:uk_message_reporter,priority:1;comment:被举报消息ID" json:"message_id"`
	ReporterID int64      `gorm:"column:reporter_id;type:bigint;not null;uniqueIndex:uk_message_reporter,priority:2;comment:举报人用户ID" json:"reporter_id"`
	Reason     string     `gorm:"column:reason;type:varchar(2000);not null;comment:举报理由" json:"reason"`
	Status     int8       `gorm:"column:status;type:tinyint;not null;default:0;index:idx_status_created,priority:1;comment:工单状态：0待处理 1已处理 2已驳回" json:"status"`
	HandledBy  *int64     `gorm:"column:handled_by;type:bigint;comment:处理该工单的管理员ID" json:"handled_by"`
	HandledAt  *time.Time `gorm:"column:handled_at;type:datetime;comment:工单处理时间" json:"handled_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;index:idx_status_created,priority:2;comment:举报时间" json:"created_at"`
}

func (*ChatReport) TableName() string {
	return TableNameChatReport
}
