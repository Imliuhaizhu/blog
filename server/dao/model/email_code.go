package model

import "time"

const TableNameEmailCode = "email_code"

// EmailCode 保存邮箱验证码，按 用途+邮箱哈希 唯一，重启服务后仍然有效。
type EmailCode struct {
	ID         int64     `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement:true;comment:主键ID" json:"id"`
	Purpose    string    `gorm:"column:purpose;type:varchar(32);not null;uniqueIndex:uk_purpose_email_hash;comment:验证码用途" json:"purpose"`
	EmailHash  string    `gorm:"column:email_hash;type:varchar(64);not null;uniqueIndex:uk_purpose_email_hash;comment:邮箱SHA-256哈希" json:"email_hash"`
	Code       string    `gorm:"column:code;type:varchar(16);not null;comment:验证码" json:"code"`
	Attempts   int32     `gorm:"column:attempts;type:int;not null;default:0;comment:错误尝试次数" json:"attempts"`
	LastSentAt time.Time `gorm:"column:last_sent_at;type:datetime;not null;comment:上次发送时间" json:"last_sent_at"`
	ExpiresAt  time.Time `gorm:"column:expires_at;type:datetime;not null;index:idx_expires_at;comment:过期时间" json:"expires_at"`
	CreatedAt  time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:创建时间" json:"created_at"`
}

// TableName EmailCode's table name
func (*EmailCode) TableName() string {
	return TableNameEmailCode
}
