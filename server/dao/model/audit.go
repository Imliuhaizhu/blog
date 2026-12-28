package model

import "time"

const TableNameAuditLog = "audit_log"

// 审计日志模块标识。
const (
	AuditModuleAdmin          = "admin"
	AuditModuleChat           = "chat"
	AuditModuleChatModeration = "chat_moderation"
)

// AuditLog 统一操作审计/审核日志，合并后台管理审计、聊天室审计与内容审核记录，只追加不修改。
type AuditLog struct {
	ID         int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement;comment:主键ID" json:"id"`
	Module     string    `gorm:"column:module;type:varchar(32);not null;default:'admin';index:idx_audit_module_time,priority:1;comment:日志所属模块：admin/chat/chat_moderation" json:"module"`
	ActorID    int64     `gorm:"column:actor_id;type:bigint;not null;default:0;index:idx_audit_actor;comment:操作人用户ID（审核记录为相关用户ID）" json:"actor_id"`
	Action     string    `gorm:"column:action;type:varchar(64);not null;comment:动作标识" json:"action"`
	TargetType string    `gorm:"column:target_type;type:varchar(32);not null;default:'';comment:对象类型" json:"target_type"`
	TargetID   int64     `gorm:"column:target_id;type:bigint;not null;default:0;comment:对象ID" json:"target_id"`
	Detail     string    `gorm:"column:detail;type:json;comment:操作详情JSON" json:"detail"`
	IP         string    `gorm:"column:ip;type:varchar(64);not null;default:'';comment:操作IP" json:"ip"`
	CreatedAt  time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;index:idx_audit_module_time,priority:2;comment:操作时间" json:"created_at"`
}

// TableName AuditLog's table name
func (*AuditLog) TableName() string { return TableNameAuditLog }
