package model

import (
	"time"

	"gorm.io/gorm"
)

// 角色与权限相关常量，避免业务代码里散落魔法数字。
const (
	RoleStatusDisabled int8 = 0
	RoleStatusEnabled  int8 = 1

	RoleSystemYes int8 = 1
	RoleSystemNo  int8 = 0

	AdminRoleCode    = "admin"
	CustomRolePrefix = "custom_"

	PermissionTypeDir  int8 = 1
	PermissionTypeMenu int8 = 2
	PermissionTypeOp   int8 = 3

	PermissionStatusDisabled int8 = 0
	PermissionStatusEnabled  int8 = 1
)

// Role 角色表：内置 admin 不可修改/停用/删除，其余为后台自定义角色；
// 角色权限以 JSON 数组保存在 permission_ids 列中。
type Role struct {
	ID            int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement;comment:角色ID" json:"id"`
	Code          string    `gorm:"column:code;type:varchar(64);not null;uniqueIndex:uk_code;comment:角色编码，代码鉴权用；自定义角色为 custom_N" json:"code"`
	Name          string    `gorm:"column:name;type:varchar(64);not null;comment:角色名称" json:"name"`
	Description   string    `gorm:"column:description;type:varchar(255);not null;default:'';comment:角色说明" json:"description"`
	Status        int8      `gorm:"column:status;type:tinyint;not null;default:1;comment:状态：1启用 0停用" json:"status"`
	IsSystem      int8      `gorm:"column:is_system;type:tinyint;not null;default:0;comment:是否内置：1是 0否" json:"is_system"`
	Sort          int32     `gorm:"column:sort;type:int;not null;default:0;comment:排序值" json:"sort"`
	PermissionIDs string    `gorm:"column:permission_ids;type:json;comment:已授权权限ID列表（JSON 数字数组）" json:"permission_ids"`
	CreatedAt     time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:创建时间" json:"created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;comment:更新时间" json:"updated_at"`
}

// TableName Role's table name
func (*Role) TableName() string { return "role" }

// PermissionIDList 返回角色已授权的权限 ID 列表。
func (r *Role) PermissionIDList() []int64 {
	return ParseInt64JSON(r.PermissionIDs)
}

// Permission 权限节点表：目录(1) → 菜单(2) → 操作(3)。
type Permission struct {
	ID          int64          `gorm:"column:id;type:bigint;primaryKey;autoIncrement;comment:权限ID" json:"id"`
	ParentID    int64          `gorm:"column:parent_id;type:bigint;not null;default:0;index:idx_parent_sort,priority:1;comment:父节点ID" json:"parent_id"`
	Code        string         `gorm:"column:code;type:varchar(64);not null;uniqueIndex:uk_code;comment:权限标识" json:"code"`
	Name        string         `gorm:"column:name;type:varchar(64);not null;comment:权限名称" json:"name"`
	Type        int8           `gorm:"column:type;type:tinyint;not null;default:3;comment:节点类型：1目录 2菜单 3操作" json:"type"`
	Path        string         `gorm:"column:path;type:varchar(128);not null;default:'';comment:前端路由，仅菜单使用" json:"path"`
	Sort        int32          `gorm:"column:sort;type:int;not null;default:0;index:idx_parent_sort,priority:2;comment:同级排序" json:"sort"`
	Status      int8           `gorm:"column:status;type:tinyint;not null;default:1;comment:状态：1启用 0停用" json:"status"`
	Description string         `gorm:"column:description;type:varchar(255);not null;default:'';comment:权限说明" json:"description"`
	CreatedAt   time.Time      `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:创建时间" json:"created_at"`
	UpdatedAt   time.Time      `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;comment:更新时间" json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at;type:datetime;index:idx_deleted_at;comment:软删除时间，删除后的节点不再复活" json:"-"`
}

// TableName Permission's table name
func (*Permission) TableName() string { return "permission" }
