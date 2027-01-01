package model

import "time"

const (
	TableNameUser              = "user"
	TableNameUserIdentity      = "user_identity"
	TableNameUserAuthState     = "user_auth_state"
	TableNameUserRole          = "user_role"
	TableNameUserPinnedArticle = "user_pinned_article"
)

// User 用户表：保存账号核心信息、个人资料与聊天室禁言状态；
// 账号安全状态见 user_auth_state，角色与置顶文章见对应关联表。
type User struct {
	ID           int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement:false;comment:主键ID，注册时生成的十位数字账号" json:"id"`
	Nickname     string    `gorm:"column:nickname;type:varchar(64);not null;comment:用户昵称（展示昵称，允许重名）" json:"nickname"`
	Email        string    `gorm:"column:email;type:varchar(255);not null;comment:绑定邮箱（AES-256-GCM 密文，登录账号）" json:"email"`
	EmailHash    string    `gorm:"column:email_hash;type:varchar(64);not null;uniqueIndex:uk_email_hash,priority:1;comment:邮箱查找哈希（SHA-256），登录查找与唯一性校验使用" json:"email_hash"`
	PasswordHash string    `gorm:"column:password_hash;type:varchar(255);not null;comment:密码哈希（SHA-256 摘要经 bcrypt 处理，禁止存明文）" json:"password_hash"`
	CreatedAt    time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:注册时间" json:"created_at"`
	// 个人资料
	Avatar         string `gorm:"column:avatar;type:varchar(255);not null;default:'';comment:头像图片访问地址" json:"avatar"`
	Signature      string `gorm:"column:signature;type:varchar(255);not null;default:'';comment:个性签名" json:"signature"`
	Address        string `gorm:"column:address;type:varchar(128);not null;default:'';comment:现居地址" json:"address"`
	Education      string `gorm:"column:education;type:text;comment:毕业院校与求学经历（纯文本）" json:"education"`
	WorkExperience string `gorm:"column:work_experience;type:text;comment:工作经历与就业情况（纯文本）" json:"work_experience"`
	SocialAccounts string `gorm:"column:social_accounts;type:text;comment:社交账号列表（JSON 数组，元素为 name/url）" json:"social_accounts"`
	TechFields     string `gorm:"column:tech_fields;type:text;comment:技术领域标签列表（JSON 字符串数组）" json:"tech_fields"`
	Hobbies        string `gorm:"column:hobbies;type:text;comment:兴趣爱好标签列表（JSON 字符串数组）" json:"hobbies"`
	// 聊天室禁言状态
	MutedUntil *time.Time `gorm:"column:muted_until;type:datetime;comment:禁言截止时间；NULL 或已过期表示未禁言" json:"muted_until"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP;autoUpdateTime;comment:最后更新时间" json:"updated_at"`
}

// TableName User's table name
func (*User) TableName() string {
	return TableNameUser
}

// UserIdentity 用户对外展示身份表：与 user 一对多，每个用户最多保存 3 条；
// role_id 与 identity 二选一：role_id 非空表示来源于角色（展示时取 role.name，角色改名自动同步），
// identity 非空表示自定义头衔。仅用于对外展示，不参与鉴权。
type UserIdentity struct {
	ID       uint64  `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement;comment:主键ID" json:"id"`
	UserID   int64   `gorm:"column:user_id;type:bigint;not null;uniqueIndex:uk_user_role,priority:1;uniqueIndex:uk_user_identity,priority:1;index:idx_user_sort,priority:1;comment:用户ID，关联 user.id" json:"user_id"`
	RoleID   *int64  `gorm:"column:role_id;type:bigint;uniqueIndex:uk_user_role,priority:2;comment:来源角色ID，关联 role.id；为 NULL 表示自定义头衔" json:"role_id"`
	Identity *string `gorm:"column:identity;type:varchar(32);uniqueIndex:uk_user_identity,priority:2;comment:自定义头衔文本（最多 20 字）；来源于角色时为 NULL，展示时取 role.name" json:"identity"`
	Sort     int32   `gorm:"column:sort;type:int;not null;default:0;index:idx_user_sort,priority:2;comment:展示顺序，1~3，越小越靠前" json:"sort"`
}

// TableName UserIdentity's table name
func (*UserIdentity) TableName() string {
	return TableNameUserIdentity
}

// UserAuthState 用户账号安全状态表：与 user 一对一，主键为 user_id。
type UserAuthState struct {
	UserID        int64      `gorm:"column:user_id;type:bigint;primaryKey;autoIncrement:false;comment:用户ID，关联 user.id" json:"user_id"`
	TokenVersion  int        `gorm:"column:token_version;type:bigint;not null;default:0;comment:令牌版本：改密/登出/封禁/角色变更时 +1，使旧 JWT 立即失效" json:"token_version"`
	BannedForever bool       `gorm:"column:banned_forever;type:tinyint(1);not null;default:0;comment:是否永久封禁：1 是 0 否" json:"banned_forever"`
	BannedUntil   *time.Time `gorm:"column:banned_until;type:datetime;comment:限时封禁截止时间；未封禁或永久封禁为 NULL" json:"banned_until"`
	BannedAt      *time.Time `gorm:"column:banned_at;type:datetime;comment:封禁操作时间" json:"banned_at"`
	BanReason     string     `gorm:"column:ban_reason;type:varchar(200);not null;default:'';comment:封禁原因（面向用户展示）" json:"ban_reason"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP;autoUpdateTime;comment:最后更新时间" json:"updated_at"`
}

// TableName UserAuthState's table name
func (*UserAuthState) TableName() string {
	return TableNameUserAuthState
}

// UserRole 用户-角色关联表：(user_id, role_id) 联合主键，保证同一用户不会重复绑定同一角色。
type UserRole struct {
	UserID int64 `gorm:"column:user_id;type:bigint;not null;primaryKey;index:idx_role_user,priority:2;comment:用户ID" json:"user_id"`
	RoleID int64 `gorm:"column:role_id;type:bigint unsigned;not null;primaryKey;index:idx_role_user,priority:1;comment:角色ID" json:"role_id"`
}

// TableName UserRole's table name
func (*UserRole) TableName() string {
	return TableNameUserRole
}

// UserPinnedArticle 用户置顶文章表：按 sort 升序展示。
type UserPinnedArticle struct {
	UserID    int64 `gorm:"column:user_id;type:bigint;not null;primaryKey;index:idx_user_sort,priority:1;comment:用户ID" json:"user_id"`
	ArticleID int64 `gorm:"column:article_id;type:bigint unsigned;not null;primaryKey;comment:文章ID" json:"article_id"`
	Sort      int32 `gorm:"column:sort;type:int;not null;default:0;index:idx_user_sort,priority:2;comment:展示顺序，越小越靠前" json:"sort"`
}

// TableName UserPinnedArticle's table name
func (*UserPinnedArticle) TableName() string {
	return TableNameUserPinnedArticle
}
