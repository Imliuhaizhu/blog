package model

import (
	"encoding/json"
	"time"
)

const (
	TableNameChatMessage = "chat_messages"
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

// ChatReportEntry 是嵌在聊天消息 reports JSON 中的一条举报记录。
type ChatReportEntry struct {
	ID         int64      `json:"id"`
	ReporterID int64      `json:"reporter_id"`
	Reason     string     `json:"reason"`
	Status     int8       `json:"status"`
	HandledBy  *int64     `json:"handled_by,omitempty"`
	HandledAt  *time.Time `json:"handled_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// ChatMessage 公共聊天室消息表。id 全局递增，兼作断线重连的补发游标。
// 举报工单以 JSON 数组保存在 reports 列中。
type ChatMessage struct {
	ID          int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement;index:idx_chat_status_id,priority:2;comment:消息ID" json:"id"`
	UserID      int64     `gorm:"column:user_id;type:bigint;not null;uniqueIndex:uk_chat_user_client,priority:1;comment:发送用户ID" json:"user_id"`
	ClientMsgID *string   `gorm:"column:client_msg_id;type:varchar(64);uniqueIndex:uk_chat_user_client,priority:2;comment:客户端消息ID（重发去重）" json:"client_msg_id,omitempty"`
	Content     string    `gorm:"column:content;type:varchar(500);not null;comment:消息内容（纯文本）" json:"content"`
	Status      int8      `gorm:"column:status;type:tinyint;not null;default:1;index:idx_chat_status_id,priority:1;comment:1正常 0已删除/屏蔽/已撤回" json:"status"`
	ReplyToID   int64     `gorm:"column:reply_to_id;type:bigint;not null;default:0;index:idx_chat_reply_to;comment:引用的消息ID" json:"reply_to_id"`
	ReplyToUser string    `gorm:"column:reply_to_username;type:varchar(64);not null;default:'';comment:被引用消息发送者昵称快照" json:"reply_to_username"`
	ReplyToText string    `gorm:"column:reply_to_content;type:varchar(500);not null;default:'';comment:被引用消息内容快照" json:"reply_to_content"`
	IPRegion    string    `gorm:"column:ip_region;type:varchar(32);not null;default:'';comment:IP归属地（地区级）" json:"ip_region"`
	Reports     string    `gorm:"column:reports;type:json;comment:举报记录列表（JSON 数组）" json:"reports"`
	CreatedAt   time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:发送时间" json:"created_at"`
}

func (*ChatMessage) TableName() string {
	return TableNameChatMessage
}

// ReportList 返回消息上的举报记录列表。
func (m *ChatMessage) ReportList() []ChatReportEntry {
	list := make([]ChatReportEntry, 0)
	if m.Reports == "" {
		return list
	}
	_ = json.Unmarshal([]byte(m.Reports), &list)
	if list == nil {
		list = make([]ChatReportEntry, 0)
	}
	return list
}

// EncodeReports 把举报列表编码为 JSON 文本。
func EncodeReports(list []ChatReportEntry) string {
	if list == nil {
		list = []ChatReportEntry{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}
