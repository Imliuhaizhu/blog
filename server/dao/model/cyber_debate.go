package model

import (
	"encoding/json"
	"time"
)

const (
	TableNameCyberDebate       = "cyber_debates"
	CyberDebateStatusDraft     = "draft"
	CyberDebateStatusRunning   = "running"
	CyberDebateStatusCompleted = "completed"
	CyberDebateStatusFailed    = "failed"
	CyberDebateStatusStopped   = "stopped"
	CyberDebateFormatStandard  = "standard"
	CyberDebateFormatQuick     = "quick"
)

// CyberDebate 赛博斗蛐蛐的一场比赛记录，消息列表以 JSON 存储在 messages 列。
type CyberDebate struct {
	ID           string                `gorm:"column:id;type:varchar(32);primaryKey;comment:比赛ID" json:"id"`
	UserID       int64                 `gorm:"column:user_id;type:bigint;not null;index:idx_cyber_debates_user,priority:1;comment:创建用户ID" json:"-"`
	IsOwner      bool                  `gorm:"-" json:"is_owner,omitempty"`
	Motion       string                `gorm:"column:motion;type:varchar(300);not null;comment:辩题" json:"motion"`
	ProStance    string                `gorm:"column:pro_stance;type:varchar(300);not null;comment:正方立场" json:"pro_stance"`
	ConStance    string                `gorm:"column:con_stance;type:varchar(300);not null;comment:反方立场" json:"con_stance"`
	Format       string                `gorm:"column:format;type:varchar(16);not null;default:standard;comment:赛制 standard/quick" json:"format"`
	Status       string                `gorm:"column:status;type:varchar(16);not null;default:draft;index:idx_cyber_debates_status,priority:1;comment:状态 draft/running/completed/failed/stopped" json:"status"`
	Stage        string                `gorm:"column:stage;type:varchar(64);not null;default:'';comment:当前环节" json:"stage"`
	ResultJSON   string                `gorm:"column:result_json;type:text;comment:评委结果JSON" json:"-"`
	MessagesJSON string                `gorm:"column:messages;type:json;comment:比赛消息列表JSON" json:"-"`
	Result       *CyberDebateVerdict   `gorm:"-" json:"result,omitempty"`
	CreatedAt    time.Time             `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;index:idx_cyber_debates_created,priority:1;comment:创建时间" json:"created_at"`
	StartedAt    *time.Time            `gorm:"column:started_at;type:datetime;comment:开始时间" json:"started_at,omitempty"`
	FinishedAt   *time.Time            `gorm:"column:finished_at;type:datetime;comment:结束时间" json:"finished_at,omitempty"`
	Messages     *[]CyberDebateMessage `gorm:"-" json:"messages,omitempty"`
}

func (*CyberDebate) TableName() string {
	return TableNameCyberDebate
}

// MessageList 返回解析后的比赛消息列表。
func (d *CyberDebate) MessageList() []CyberDebateMessage {
	list := make([]CyberDebateMessage, 0)
	if d.MessagesJSON == "" {
		return list
	}
	_ = json.Unmarshal([]byte(d.MessagesJSON), &list)
	if list == nil {
		list = make([]CyberDebateMessage, 0)
	}
	return list
}

// EncodeDebateMessages 把消息列表编码为 JSON 文本。
func EncodeDebateMessages(list []CyberDebateMessage) string {
	if list == nil {
		list = []CyberDebateMessage{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// CyberDebateMessage 辩论过程中的一条完整消息，流式临时消息不落库。
type CyberDebateMessage struct {
	ID        int64     `json:"id"`
	DebateID  string    `json:"debate_id"`
	Role      string    `json:"role"`
	Side      string    `json:"side"`
	Speaker   string    `json:"speaker"`
	Content   string    `json:"content"`
	Stage     string    `json:"stage"`
	CreatedAt time.Time `json:"created_at"`
}

// CyberDebateVerdict 是 AI 评委的最终裁决结果。
type CyberDebateVerdict struct {
	Winner      string `json:"winner"`
	ProScore    int    `json:"pro_score"`
	ConScore    int    `json:"con_score"`
	BestDebater string `json:"best_debater"`
	Reason      string `json:"reason"`
	Summary     string `json:"summary"`
}
