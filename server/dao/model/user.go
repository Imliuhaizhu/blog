package model

import "time"

const TableNameUser = "user"

// User 用户表：合并账号、个人资料、账号安全状态、聊天室状态与角色列表。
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
	PinnedArticles string `gorm:"column:pinned_articles;type:text;comment:置顶文章ID列表（JSON 数字数组，顺序即展示顺序）" json:"pinned_articles"`
	Identity       string `gorm:"column:identity;type:varchar(32);not null;default:'';comment:自定义对外身份标识；为空时默认取最高启用的角色名称" json:"identity"`

	// 账号安全状态
	TokenVersion  int        `gorm:"column:token_version;type:bigint;not null;default:0;comment:令牌版本：改密/登出/封禁/角色变更时 +1，使旧 JWT 立即失效" json:"token_version"`
	BannedForever bool       `gorm:"column:banned_forever;type:tinyint(1);not null;default:0;comment:是否永久封禁：1 是 0 否" json:"banned_forever"`
	BannedUntil   *time.Time `gorm:"column:banned_until;type:datetime;comment:限时封禁截止时间；未封禁或永久封禁为 NULL" json:"banned_until"`
	BannedAt      *time.Time `gorm:"column:banned_at;type:datetime;comment:封禁操作时间" json:"banned_at"`
	BanReason     string     `gorm:"column:ban_reason;type:varchar(200);not null;default:'';comment:封禁原因（面向用户展示）" json:"ban_reason"`
	DeletedAt     *time.Time `gorm:"column:deleted_at;type:datetime;comment:账号注销时间；非 NULL 表示账号已注销不可用" json:"deleted_at"`

	// 聊天室状态
	RealNameStatus int8       `gorm:"column:real_name_status;type:tinyint;not null;default:0;comment:实名认证状态（预留）：0 未实名，1 已实名" json:"real_name_status"`
	PhoneMasked    *string    `gorm:"column:phone_masked;type:varchar(20);comment:实名认证预留的脱敏手机号" json:"phone_masked,omitempty"`
	IPRegion       string     `gorm:"column:ip_region;type:varchar(32);not null;default:'';comment:最近一次在聊天室的 IP 归属地（地区级）" json:"ip_region"`
	MutedUntil     *time.Time `gorm:"column:muted_until;type:datetime;comment:禁言截止时间；NULL 或已过期表示未禁言" json:"muted_until"`

	// 角色列表（JSON 数字数组，关联 role.id）
	RoleIDs string `gorm:"column:role_ids;type:json;comment:用户角色ID列表（JSON 数字数组）" json:"role_ids"`

	UpdatedAt time.Time `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP;autoUpdateTime;comment:最后更新时间" json:"updated_at"`
}

// TableName User's table name
func (*User) TableName() string {
	return TableNameUser
}

// RoleIDList 返回用户的角色 ID 列表。
func (u *User) RoleIDList() []int64 {
	return ParseInt64JSON(u.RoleIDs)
}
