package chat

import (
	api "blog/api/chat"
	"blog/dao"
	"blog/dao/authstate"
	"blog/dao/model"
	"blog/dao/rbac"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrUserNotFound    = errors.New("用户不存在")
	ErrMessageNotFound = errors.New("消息不存在或已被删除")
	ErrNotMessageOwner = errors.New("只能撤回自己的消息")
	ErrRecallExpired   = errors.New("超过 2 分钟的消息不能撤回")
	ErrSelfReport      = errors.New("不能举报自己的消息")
	ErrDuplicateReport = errors.New("你已举报过该消息")
	ErrReportNotFound  = errors.New("举报工单不存在")
	ErrReportHandled   = errors.New("举报工单已处理")
	ErrTargetAdmin     = errors.New("不能操作管理员账号")
	ErrUserNotBanned   = errors.New("该用户不在黑名单中")
	ErrUserNotMuted    = errors.New("该用户当前不在禁言中")
)

// User 是聊天室使用的用户状态快照（来自合并后的 user 表）。
type User struct {
	ID             int64
	Nickname       string
	Identity       string
	Avatar         string
	Role           int32
	TokenVersion   int
	RealNameStatus int8
	MutedUntil     *time.Time
	BannedForever  bool
	BannedUntil    *time.Time
	Deleted        bool
}

func (u *User) IsBannedAt(t time.Time) bool {
	if u.BannedForever {
		return true
	}
	return u.BannedUntil != nil && t.Before(*u.BannedUntil)
}

func (u *User) IsMutedAt(t time.Time) bool {
	return u.MutedUntil != nil && t.Before(*u.MutedUntil)
}

func (u *User) MuteRemainingMinutes(t time.Time) int {
	if u.MutedUntil == nil || !t.Before(*u.MutedUntil) {
		return 0
	}
	remaining := int(u.MutedUntil.Sub(t).Minutes())
	if remaining < 1 {
		remaining = 1
	}
	return remaining
}

// StoredMessage 是聊天消息的对外结构。
type StoredMessage struct {
	ID              int64
	UserID          int64
	Username        string
	Identity        string
	Avatar          string
	Content         string
	ReplyToID       int64
	ReplyToUsername string
	ReplyToContent  string
	IPRegion        string
	CreatedAt       time.Time
	ClientMsgID     string
}

// ReplySnapshot 是被引用消息的展示快照，保存时固化昵称与内容，避免原消息被删除后引用失效。
type ReplySnapshot struct {
	ID       int64
	Username string
	Content  string
}

// GetReplySnapshot 读取仍然正常可见的被引用消息快照；已删除或已撤回的消息不可被引用。
func GetReplySnapshot(messageID int64) (*ReplySnapshot, error) {
	var row struct {
		ID       int64  `gorm:"column:id"`
		Username string `gorm:"column:username"`
		Content  string `gorm:"column:content"`
	}
	err := dao.Db.Table("chat_messages AS m").
		Select("m.id, COALESCE(NULLIF(u.nickname, ''), '已注销用户') AS username, m.content").
		Joins("LEFT JOIN `user` AS u ON u.id = m.user_id").
		Where("m.id = ? AND m.status = ?", messageID, model.ChatMessageStatusNormal).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrMessageNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ReplySnapshot{
		ID:       row.ID,
		Username: row.Username,
		Content:  truncateRunes(strings.TrimSpace(row.Content), 120),
	}, nil
}

// LoadUserState 读取用户及聊天室相关状态（全部来自 user 表）。
func LoadUserState(uid int64) (*User, error) {
	var u model.User
	err := dao.Db.Select("id, nickname, avatar, real_name_status, muted_until, token_version, banned_forever, banned_until, deleted_at").
		First(&u, uid).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	role := int32(0)
	if rbac.IsAdminUser(u.ID) {
		role = 1
	}
	deleted := u.DeletedAt != nil && !u.DeletedAt.IsZero()
	user := &User{
		ID:             u.ID,
		Nickname:       u.Nickname,
		Identity:       rbac.LoadDisplayIdentity(u.ID),
		Avatar:         u.Avatar,
		Role:           role,
		TokenVersion:   u.TokenVersion,
		RealNameStatus: u.RealNameStatus,
		MutedUntil:     u.MutedUntil,
		BannedForever:  u.BannedForever,
		BannedUntil:    u.BannedUntil,
		Deleted:        deleted,
	}
	return user, nil
}

// RecordAudit 写入统一审计日志（module=chat）；失败只记录到标准日志，不影响主流程。
func RecordAudit(actorID int64, action, targetType string, targetID *int64, detail map[string]any, ip string) {
	payload := "{}"
	if len(detail) > 0 {
		if data, err := json.Marshal(detail); err == nil {
			payload = string(data)
		}
	}
	tid := int64(0)
	if targetID != nil {
		tid = *targetID
	}
	entry := model.AuditLog{
		Module:     model.AuditModuleChat,
		ActorID:    actorID,
		Action:     action,
		TargetType: targetType,
		TargetID:   tid,
		Detail:     payload,
		IP:         truncateRunes(ip, 64),
	}
	if err := dao.Db.Create(&entry).Error; err != nil {
		log.Printf("写入聊天室审计日志失败: %v", err)
	}
}

// RecordModeration 写入内容审核/处置记录（module=chat_moderation）。
func RecordModeration(userID int64, messageID *int64, source, action, detail string) {
	targetType := "user"
	targetID := userID
	if messageID != nil {
		targetType = "message"
		targetID = *messageID
	}
	payload, _ := json.Marshal(map[string]any{
		"source": source,
		"detail": truncateRunes(detail, 255),
	})
	entry := model.AuditLog{
		Module:     model.AuditModuleChatModeration,
		ActorID:    userID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     string(payload),
	}
	if err := dao.Db.Create(&entry).Error; err != nil {
		log.Printf("写入聊天室审核记录失败: %v", err)
	}
}

// SaveMessage 落库一条消息。duplicate=true 表示同一用户重复的 client_msg_id，按重发忽略。
func SaveMessage(user *User, clientMsgID, content, ipRegion string, reply *ReplySnapshot) (StoredMessage, bool, error) {
	if clientMsgID != "" {
		var existing model.ChatMessage
		err := dao.Db.Select("id").Where("user_id = ? AND client_msg_id = ?", user.ID, clientMsgID).First(&existing).Error
		if err == nil {
			return StoredMessage{}, true, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return StoredMessage{}, false, err
		}
	}

	var clientIDPtr *string
	if clientMsgID != "" {
		cid := clientMsgID
		clientIDPtr = &cid
	}
	record := model.ChatMessage{
		UserID:      user.ID,
		ClientMsgID: clientIDPtr,
		Content:     content,
		Status:      model.ChatMessageStatusNormal,
		IPRegion:    ipRegion,
		Reports:     "[]",
		CreatedAt:   time.Now(),
	}
	if reply != nil {
		record.ReplyToID = reply.ID
		record.ReplyToUser = reply.Username
		record.ReplyToText = reply.Content
	}
	if err := dao.Db.Create(&record).Error; err != nil {
		if isDuplicateErr(err) {
			return StoredMessage{}, true, nil
		}
		return StoredMessage{}, false, err
	}

	return StoredMessage{
		ID:              record.ID,
		UserID:          user.ID,
		Username:        user.Nickname,
		Identity:        user.Identity,
		Avatar:          user.Avatar,
		Content:         record.Content,
		ReplyToID:       record.ReplyToID,
		ReplyToUsername: record.ReplyToUser,
		ReplyToContent:  record.ReplyToText,
		IPRegion:        record.IPRegion,
		CreatedAt:       record.CreatedAt,
	}, false, nil
}

type messageRow struct {
	ID              int64     `gorm:"column:id"`
	UserID          int64     `gorm:"column:user_id"`
	Username        string    `gorm:"column:username"`
	Avatar          string    `gorm:"column:avatar"`
	Content         string    `gorm:"column:content"`
	ReplyToID       int64     `gorm:"column:reply_to_id"`
	ReplyToUsername string    `gorm:"column:reply_to_username"`
	ReplyToContent  string    `gorm:"column:reply_to_content"`
	IPRegion        string    `gorm:"column:ip_region"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func queryMessages(baseQuery func(*gorm.DB) *gorm.DB, order string, limit int) ([]StoredMessage, error) {
	var rows []messageRow
	query := dao.Db.Table("chat_messages AS m").
		Select("m.id, m.user_id, COALESCE(NULLIF(u.nickname, ''), '已注销用户') AS username, "+
			"COALESCE(u.avatar, '') AS avatar, m.content, "+
			"m.reply_to_id, m.reply_to_username, m.reply_to_content, m.ip_region, m.created_at").
		Joins("LEFT JOIN `user` AS u ON u.id = m.user_id").
		Where("m.status = ?", model.ChatMessageStatusNormal)
	query = baseQuery(query)
	if err := query.Order(order).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	list := make([]StoredMessage, 0, len(rows))
	userIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		userIDs = append(userIDs, row.UserID)
	}
	identities := rbac.LoadDisplayIdentities(userIDs)
	for _, row := range rows {
		list = append(list, StoredMessage{
			ID:              row.ID,
			UserID:          row.UserID,
			Username:        row.Username,
			Identity:        identities[row.UserID].Final,
			Avatar:          row.Avatar,
			Content:         row.Content,
			ReplyToID:       row.ReplyToID,
			ReplyToUsername: row.ReplyToUsername,
			ReplyToContent:  row.ReplyToContent,
			IPRegion:        row.IPRegion,
			CreatedAt:       row.CreatedAt,
		})
	}
	return list, nil
}

// QueryHistory 按 before_id 向前分页查询正常消息，返回按 id 升序排列的一页。
func QueryHistory(beforeID int64, limit int) ([]StoredMessage, error) {
	settings := LoadSettings()
	if limit <= 0 {
		limit = settings.InitialHistoryLimit
	}
	if limit > settings.MaxHistoryLimit {
		limit = settings.MaxHistoryLimit
	}
	list, err := queryMessages(func(q *gorm.DB) *gorm.DB {
		if beforeID > 0 {
			return q.Where("m.id < ?", beforeID)
		}
		return q
	}, "m.id DESC", limit)
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

// QueryMessagesAfter 查询 id > lastID 的正常消息，用于断线重连后 sync 补发。
func QueryMessagesAfter(lastID int64, limit int) ([]StoredMessage, error) {
	maxLimit := LoadSettings().MaxSyncMessages
	if limit <= 0 || limit > maxLimit {
		limit = maxLimit
	}
	return queryMessages(func(q *gorm.DB) *gorm.DB {
		return q.Where("m.id > ?", lastID)
	}, "m.id ASC", limit)
}

// RecallMessage 由消息发送者本人在发送后 2 分钟内撤回消息：
// 消息标记为已删除（不再出现在历史和补发中），并同步改写引用该消息的引用快照内容。
func RecallMessage(messageID, userID int64) error {
	var msg model.ChatMessage
	if err := dao.Db.Select("id, user_id, status, created_at").First(&msg, messageID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrMessageNotFound
		}
		return err
	}
	if msg.Status != model.ChatMessageStatusNormal {
		return ErrMessageNotFound
	}
	if msg.UserID != userID {
		return ErrNotMessageOwner
	}
	if time.Since(msg.CreatedAt) > LoadSettings().RecallWindow {
		return ErrRecallExpired
	}

	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.ChatMessage{}).
			Where("id = ? AND user_id = ? AND status = ?", messageID, userID, model.ChatMessageStatusNormal).
			Update("status", model.ChatMessageStatusDeleted)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrMessageNotFound
		}
		return tx.Model(&model.ChatMessage{}).
			Where("reply_to_id = ?", messageID).
			Update("reply_to_content", "该消息已撤回").Error
	})
	if err != nil {
		return err
	}
	RecordModeration(userID, &messageID, "self", "recall", "用户撤回消息")
	return nil
}

// CreateReport 在消息行的 reports JSON 中追加一条举报记录并返回举报 ID。
func CreateReport(messageID, reporterID int64, reason string) (int64, error) {
	var reportID int64
	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		var msg model.ChatMessage
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id, user_id, status, reports").
			First(&msg, messageID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrMessageNotFound
			}
			return err
		}
		if msg.Status != model.ChatMessageStatusNormal {
			return ErrMessageNotFound
		}
		if msg.UserID == reporterID {
			return ErrSelfReport
		}
		reports := msg.ReportList()
		for _, item := range reports {
			if item.ReporterID == reporterID {
				return ErrDuplicateReport
			}
		}
		reportID = messageID*1000 + int64(len(reports)+1)
		reports = append(reports, model.ChatReportEntry{
			ID:         reportID,
			ReporterID: reporterID,
			Reason:     reason,
			Status:     model.ChatReportStatusPending,
			CreatedAt:  time.Now(),
		})
		return tx.Model(&model.ChatMessage{}).
			Where("id = ?", messageID).
			UpdateColumn("reports", model.EncodeReports(reports)).Error
	})
	if err != nil {
		return 0, err
	}
	return reportID, nil
}

func ListReports(status int8, limit int) ([]api.ReportItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows []struct {
		ID              int64  `gorm:"column:id"`
		UserID          int64  `gorm:"column:user_id"`
		Content         string `gorm:"column:content"`
		Status          int8   `gorm:"column:status"`
		Reports         string `gorm:"column:reports"`
		MessageUsername string `gorm:"column:message_username"`
	}
	if err := dao.Db.Table("chat_messages AS m").
		Select("m.id, m.user_id, m.content, m.status, m.reports, " +
			"COALESCE(NULLIF(u.nickname, ''), '已注销用户') AS message_username").
		Joins("LEFT JOIN `user` AS u ON u.id = m.user_id").
		Where("m.reports IS NOT NULL AND m.reports <> '' AND m.reports <> '[]'").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]api.ReportItem, 0)
	for _, row := range rows {
		msg := model.ChatMessage{Reports: row.Reports}
		for _, entry := range msg.ReportList() {
			if status >= 0 && entry.Status != status {
				continue
			}
			items = append(items, api.ReportItem{
				ID:              entry.ID,
				MessageID:       row.ID,
				ReporterID:      entry.ReporterID,
				Reason:          entry.Reason,
				Status:          entry.Status,
				HandledBy:       entry.HandledBy,
				HandledAt:       entry.HandledAt,
				CreatedAt:       entry.CreatedAt,
				MessageContent:  row.Content,
				MessageUsername: row.MessageUsername,
				MessageStatus:   row.Status,
				MessageUserID:   row.UserID,
			})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func loadTargetUser(userID int64) (*User, error) {
	user, err := LoadUserState(userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return user, nil
}

func setStateUpdates(userID int64, updates map[string]any) error {
	return setStateUpdatesTx(dao.Db, userID, updates)
}

func setStateUpdatesTx(db *gorm.DB, userID int64, updates map[string]any) error {
	updates["updated_at"] = time.Now()
	res := db.Model(&model.User{}).Where("id = ?", userID).UpdateColumns(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}

// MuteUser 禁言用户并记录审计/审核日志。
func MuteUser(userID int64, minutes int, adminID int64, ip, source string, messageID *int64, detail string) (time.Time, error) {
	maxMinutes := LoadSettings().MaxMuteMinutes
	if minutes < 1 || minutes > maxMinutes {
		return time.Time{}, fmt.Errorf("禁言时长需在 1~%d 分钟之间", maxMinutes)
	}
	target, err := loadTargetUser(userID)
	if err != nil {
		return time.Time{}, err
	}
	if target.Role == 1 {
		return time.Time{}, ErrTargetAdmin
	}
	until := time.Now().Add(time.Duration(minutes) * time.Minute)
	if err := setStateUpdates(userID, map[string]any{"muted_until": until}); err != nil {
		return time.Time{}, err
	}
	RecordAudit(adminID, "mute", "user", &userID, map[string]any{
		"minutes":     minutes,
		"source":      source,
		"muted_until": until.Format(time.RFC3339),
	}, ip)
	if detail == "" {
		detail = fmt.Sprintf("禁言 %d 分钟", minutes)
	}
	RecordModeration(userID, messageID, source, "mute", detail)
	return until, nil
}

// BanUser 封禁用户：写入封禁状态并递增 token_version，使旧 JWT 立即失效。
// permanent=true 表示永久封禁（忽略 hours）；否则 hours 需在 1~8760 之间。
func BanUser(userID int64, hours int, permanent bool, reason string, adminID int64, ip string) (*time.Time, error) {
	settings := LoadSettings()
	if !permanent && (hours < 1 || hours > settings.MaxBanHours) {
		return nil, fmt.Errorf("封禁时长需在 1~%d 小时之间", settings.MaxBanHours)
	}
	target, err := loadTargetUser(userID)
	if err != nil {
		return nil, err
	}
	if target.Role == 1 {
		return nil, ErrTargetAdmin
	}
	now := time.Now()
	reason = truncateRunes(strings.TrimSpace(reason), settings.BanReasonMaxLength)
	var until *time.Time
	if !permanent {
		t := now.Add(time.Duration(hours) * time.Hour)
		until = &t
	}

	if err := authstate.Ban(userID, permanent, until, reason, now); err != nil {
		return nil, err
	}

	detail := map[string]any{
		"hours":     hours,
		"permanent": permanent,
		"reason":    reason,
	}
	modDetail := fmt.Sprintf("封禁 %d 小时", hours)
	if permanent {
		detail["banned_until"] = "永久"
		modDetail = "永久封禁"
	} else {
		detail["banned_until"] = until.Format(time.RFC3339)
	}
	if reason != "" {
		modDetail += "：" + reason
	}
	RecordAudit(adminID, "ban", "user", &userID, detail, ip)
	RecordModeration(userID, nil, "manual", "mute", modDetail)
	return until, nil
}

// ListBannedUsers 查询当前生效的聊天室黑名单（永久封禁 + 未到期的限时封禁）。
func ListBannedUsers(limit int) ([]api.BannedUserItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	items := make([]api.BannedUserItem, 0)
	now := time.Now()
	err := dao.Db.Model(&model.User{}).
		Select("id AS user_id, COALESCE(NULLIF(nickname, ''), '已注销用户') AS username, banned_forever, banned_until, banned_at, ban_reason").
		Where("banned_forever = ? OR (banned_until IS NOT NULL AND banned_until > ?)", true, now).
		Order("banned_at DESC, id DESC").
		Limit(limit).
		Scan(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// UnbanUser 解除封禁（移出黑名单）。解除后用户需重新登录获取新版本令牌。
func UnbanUser(userID int64, adminID int64, ip string) error {
	if _, err := loadTargetUser(userID); err != nil {
		return err
	}
	removed, err := authstate.Unban(userID)
	if err != nil {
		return err
	}
	if !removed {
		return ErrUserNotBanned
	}
	RecordAudit(adminID, "unban", "user", &userID, nil, ip)
	return nil
}

// ListMutedUsers 查询当前仍在禁言中的用户。
func ListMutedUsers(limit int) ([]api.MutedUserItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	items := make([]api.MutedUserItem, 0)
	err := dao.Db.Model(&model.User{}).
		Select("id AS user_id, COALESCE(NULLIF(nickname, ''), '已注销用户') AS username, muted_until").
		Where("muted_until IS NOT NULL AND muted_until > ?", time.Now()).
		Order("muted_until ASC, id ASC").
		Limit(limit).
		Scan(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// UnmuteUser 解除禁言并发送审计日志。
func UnmuteUser(userID int64, adminID int64, ip string) error {
	if _, err := loadTargetUser(userID); err != nil {
		return err
	}
	res := dao.Db.Model(&model.User{}).
		Where("id = ? AND muted_until IS NOT NULL AND muted_until > ?", userID, time.Now()).
		UpdateColumns(map[string]any{
			"muted_until": nil,
			"updated_at":  time.Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserNotMuted
	}
	RecordAudit(adminID, "unmute", "user", &userID, nil, ip)
	RecordModeration(userID, nil, "manual", "unmute", "管理员解除禁言")
	return nil
}

const globalSettingID = 1

// ChatSetting 是聊天室全局设置快照，持久化在 config 表的 chat.global_muted 配置项中。
type ChatSetting struct {
	ID          int
	GlobalMuted bool
	UpdatedBy   int64
	UpdatedAt   time.Time
}

type chatSettingPayload struct {
	GlobalMuted bool   `json:"global_muted"`
	UpdatedBy   int64  `json:"updated_by"`
	UpdatedAt   string `json:"updated_at"`
}

func parseChatSetting(raw string) ChatSetting {
	setting := ChatSetting{ID: globalSettingID}
	if strings.TrimSpace(raw) == "" {
		return setting
	}
	var payload chatSettingPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return setting
	}
	setting.GlobalMuted = payload.GlobalMuted
	setting.UpdatedBy = payload.UpdatedBy
	if payload.UpdatedAt != "" {
		if t, err := time.Parse(time.RFC3339, payload.UpdatedAt); err == nil {
			setting.UpdatedAt = t
		}
	}
	return setting
}

// GetChatSetting 读取聊天室全局设置，配置缺失时返回默认关闭状态。
func GetChatSetting() (*ChatSetting, error) {
	raw, ok := dao.ConfigValue(KeyGlobalMuted)
	if !ok {
		return &ChatSetting{ID: globalSettingID}, nil
	}
	setting := parseChatSetting(raw)
	return &setting, nil
}

// GetGlobalMuted 返回是否开启全员禁言。
func GetGlobalMuted() (bool, error) {
	setting, err := GetChatSetting()
	if err != nil {
		return false, err
	}
	return setting.GlobalMuted, nil
}

// SetGlobalMuted 开启/关闭全员禁言并写入审计日志。
func SetGlobalMuted(enabled bool, adminID int64, ip string) (*ChatSetting, error) {
	now := time.Now()
	payload := chatSettingPayload{
		GlobalMuted: enabled,
		UpdatedBy:   adminID,
		UpdatedAt:   now.Format(time.RFC3339),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	value := string(raw)

	var cfg model.Config
	err = dao.Db.Where("name = ?", KeyGlobalMuted).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := dao.Db.Create(&model.Config{
			Name:      KeyGlobalMuted,
			Value:     value,
			GroupName: ConfigGroup,
			Remarks:   "聊天室全员禁言设置（JSON，包含开关、操作人与时间）",
		}).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		if err := dao.Db.Model(&model.Config{}).Where("id = ?", cfg.ID).Update("value", value).Error; err != nil {
			return nil, err
		}
	}
	dao.InvalidateConfigCache()

	action := "global_mute_off"
	if enabled {
		action = "global_mute_on"
	}
	RecordAudit(adminID, action, "chat", nil, map[string]any{"global_muted": enabled}, ip)
	return &ChatSetting{
		ID:          globalSettingID,
		GlobalMuted: enabled,
		UpdatedBy:   adminID,
		UpdatedAt:   now,
	}, nil
}

// SoftDeleteMessage 软删除消息（status=0，保留证据）并记录审计与审核日志。
func SoftDeleteMessage(messageID, adminID int64, ip, source string, reportID *int64) error {
	var msg model.ChatMessage
	if err := dao.Db.Select("id, user_id, status").First(&msg, messageID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrMessageNotFound
		}
		return err
	}
	if err := dao.Db.Model(&model.ChatMessage{}).Where("id = ?", messageID).Update("status", model.ChatMessageStatusDeleted).Error; err != nil {
		return err
	}
	detail := map[string]any{"message_id": messageID}
	if reportID != nil {
		detail["report_id"] = *reportID
	}
	RecordAudit(adminID, "delete_msg", "message", &messageID, detail, ip)
	RecordModeration(msg.UserID, &messageID, source, "delete", "管理员删除违规消息")
	return nil
}

// ReportHandleResult 是处理举报工单后的返回信息。
type ReportHandleResult struct {
	ReportID         int64
	Action           string
	DeletedMessageID int64
	MutedUserID      int64
	MutedUntil       *time.Time
	MutedMinutes     int
}

// HandleReport 处理举报工单：delete 删除消息，mute 禁言被举报人，dismiss 驳回。
// 消息、用户状态与举报记录在同一事务内更新，避免出现消息已删但工单仍待处理的不一致。
func HandleReport(reportID, adminID int64, action string, minutes int, ip string) (*ReportHandleResult, error) {
	messageID := reportID / 1000
	if messageID <= 0 {
		return nil, ErrReportNotFound
	}

	result := &ReportHandleResult{ReportID: reportID, Action: action}
	now := time.Now()
	var messageUserID int64
	var mutedUntil time.Time

	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		var msg model.ChatMessage
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id, user_id, status, reports").
			First(&msg, messageID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrReportNotFound
			}
			return err
		}
		reports := msg.ReportList()
		idx := -1
		for i := range reports {
			if reports[i].ID == reportID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return ErrReportNotFound
		}
		if reports[idx].Status != model.ChatReportStatusPending {
			return ErrReportHandled
		}
		messageUserID = msg.UserID

		nextStatus := model.ChatReportStatusHandled
		messageStatus := msg.Status
		switch action {
		case "delete":
			messageStatus = model.ChatMessageStatusDeleted
			result.DeletedMessageID = messageID
		case "mute":
			if rbac.IsAdminUser(msg.UserID) {
				return ErrTargetAdmin
			}
			if minutes <= 0 {
				minutes = 60
			}
			if maxMinutes := LoadSettings().MaxMuteMinutes; minutes > maxMinutes {
				minutes = maxMinutes
			}
			mutedUntil = now.Add(time.Duration(minutes) * time.Minute)
			if err := setStateUpdatesTx(tx, msg.UserID, map[string]any{"muted_until": mutedUntil}); err != nil {
				return err
			}
			result.MutedUserID = msg.UserID
			result.MutedUntil = &mutedUntil
			result.MutedMinutes = minutes
		case "dismiss":
			nextStatus = model.ChatReportStatusDismissed
		default:
			return fmt.Errorf("不支持的处置动作")
		}

		reports[idx].Status = nextStatus
		reports[idx].HandledBy = &adminID
		reports[idx].HandledAt = &now
		updates := map[string]any{
			"reports": model.EncodeReports(reports),
			"status":  messageStatus,
		}
		return tx.Model(&model.ChatMessage{}).Where("id = ?", messageID).UpdateColumns(updates).Error
	})
	if err != nil {
		return nil, err
	}

	// 事务提交成功后再写审计与审核日志（日志失败不影响已完成的处置）。
	switch action {
	case "delete":
		RecordAudit(adminID, "delete_msg", "message", &messageID, map[string]any{
			"message_id": messageID,
			"report_id":  reportID,
		}, ip)
		RecordModeration(messageUserID, &messageID, "report", "delete", "管理员删除违规消息")
	case "mute":
		RecordAudit(adminID, "mute", "user", &result.MutedUserID, map[string]any{
			"minutes":     result.MutedMinutes,
			"source":      "report",
			"muted_until": mutedUntil.Format(time.RFC3339),
		}, ip)
		RecordModeration(result.MutedUserID, &messageID, "report", "mute", "举报核实：禁言处理")
	}

	detail := map[string]any{
		"report_id":  reportID,
		"message_id": messageID,
		"action":     action,
	}
	if result.MutedUserID > 0 {
		detail["muted_user_id"] = result.MutedUserID
		detail["minutes"] = result.MutedMinutes
	}
	RecordAudit(adminID, "handle_report", "report", &reportID, detail, ip)
	return result, nil
}

// ListUserComments 查询指定用户最近发表的评论（含待审/已发布/已驳回）。
func ListUserComments(userID int64, limit int) ([]api.UserCommentItem, int64, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	build := func() *gorm.DB {
		return dao.Db.Table(model.TableNameComment+" AS c").
			Joins("LEFT JOIN article AS a ON a.id = c.article_id").
			Where("c.user_id = ?", userID)
	}
	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]api.UserCommentItem, 0)
	err := build().
		Select("c.id, c.article_id, COALESCE(a.title, '') AS article_title, c.content, c.status, c.ai_status, c.ai_reason, c.created_at").
		Order("c.id DESC").
		Limit(limit).
		Scan(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func isDuplicateErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate entry") || strings.Contains(msg, "1062")
}

func escapeLike(value string) string {
	return strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(value)
}

// ListAdminMessages 后台分页查询聊天消息，可按状态、关键词（内容/昵称）与用户ID筛选。
func ListAdminMessages(keyword string, status int8, userID int64, page, pageSize int) ([]api.AdminMessageItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	kw := strings.TrimSpace(keyword)
	like := "%" + escapeLike(kw) + "%"

	build := func() *gorm.DB {
		query := dao.Db.Table("chat_messages AS m").
			Joins("LEFT JOIN `user` AS u ON u.id = m.user_id")
		if status >= 0 {
			query = query.Where("m.status = ?", status)
		}
		if userID > 0 {
			query = query.Where("m.user_id = ?", userID)
		}
		if kw != "" {
			query = query.Where("(m.content LIKE ? OR u.nickname LIKE ?)", like, like)
		}
		return query
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]api.AdminMessageItem, 0)
	err := build().
		Select("m.id, m.user_id, COALESCE(NULLIF(u.nickname, ''), '已注销用户') AS username, m.content, m.status, m.ip_region, m.created_at").
		Order("m.id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Scan(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ChatStats 是后台聊天室概览统计。
type ChatStats struct {
	TotalMessages   int64
	TodayMessages   int64
	NormalMessages  int64
	DeletedMessages int64
	TotalReports    int64
	PendingReports  int64
	MutedUsers      int64
	BannedUsers     int64
}

// GetChatStats 统计消息、举报与用户处置数量。
func GetChatStats() (*ChatStats, error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	stats := &ChatStats{}
	queries := []struct {
		dest  *int64
		model any
		where string
		args  []any
	}{
		{&stats.TotalMessages, &model.ChatMessage{}, "", nil},
		{&stats.TodayMessages, &model.ChatMessage{}, "created_at >= ?", []any{startOfDay}},
		{&stats.NormalMessages, &model.ChatMessage{}, "status = ?", []any{model.ChatMessageStatusNormal}},
		{&stats.DeletedMessages, &model.ChatMessage{}, "status = ?", []any{model.ChatMessageStatusDeleted}},
		{&stats.MutedUsers, &model.User{}, "muted_until IS NOT NULL AND muted_until > ?", []any{now}},
		{&stats.BannedUsers, &model.User{}, "banned_forever = ? OR (banned_until IS NOT NULL AND banned_until > ?)", []any{true, now}},
	}
	for _, query := range queries {
		db := dao.Db.Model(query.model)
		if query.where != "" {
			db = db.Where(query.where, query.args...)
		}
		if err := db.Count(query.dest).Error; err != nil {
			return nil, err
		}
	}

	// 举报统计：举报记录内嵌在消息 JSON 中，读出后逐条计数。
	var messages []model.ChatMessage
	if err := dao.Db.Model(&model.ChatMessage{}).
		Select("reports").
		Where("reports IS NOT NULL AND reports <> '' AND reports <> '[]'").
		Find(&messages).Error; err != nil {
		return nil, err
	}
	for _, msg := range messages {
		for _, entry := range msg.ReportList() {
			stats.TotalReports++
			if entry.Status == model.ChatReportStatusPending {
				stats.PendingReports++
			}
		}
	}
	return stats, nil
}

func truncateRunes(value string, max int) string {
	if max <= 0 || utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max])
}
