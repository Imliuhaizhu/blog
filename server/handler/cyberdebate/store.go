package cyberdebate

import (
	"encoding/json"
	"errors"
	"time"

	"blog/dao"
	"blog/dao/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrNotFound = errors.New("cyber debate not found")

func decodeResult(d *model.CyberDebate) {
	if d == nil || d.ResultJSON == "" {
		return
	}
	var v model.CyberDebateVerdict
	if err := json.Unmarshal([]byte(d.ResultJSON), &v); err == nil {
		d.Result = &v
	}
}

func CreateDebate(d *model.CyberDebate) error {
	if d.MessagesJSON == "" {
		d.MessagesJSON = "[]"
	}
	return dao.Db.Create(d).Error
}

// ListDebates 返回最近的非草稿比赛；创建者本人（或管理员）额外能看到自己的草稿。
func ListDebates(limit int, viewerID int64, includeDrafts bool) ([]model.CyberDebate, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	list := make([]model.CyberDebate, 0, limit)
	query := dao.Db.Model(&model.CyberDebate{})
	if includeDrafts {
		// 管理员可查看全部草稿
	} else if viewerID > 0 {
		query = query.Where("status <> ? OR user_id = ?", model.CyberDebateStatusDraft, viewerID)
	} else {
		query = query.Where("status <> ?", model.CyberDebateStatusDraft)
	}
	if err := query.Order("created_at DESC").Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	for i := range list {
		decodeResult(&list[i])
	}
	return list, nil
}

// CountDraftsByUser 统计用户当前未开始的草稿数量，用于限制草稿堆积。
func CountDraftsByUser(userID int64) (int64, error) {
	var count int64
	err := dao.Db.Model(&model.CyberDebate{}).
		Where("user_id = ? AND status = ?", userID, model.CyberDebateStatusDraft).
		Count(&count).Error
	return count, err
}

// LastStartedAt 返回用户最近一次开赛时间，没有开赛记录时返回零值。
func LastStartedAt(userID int64) (time.Time, error) {
	var d model.CyberDebate
	err := dao.Db.Select("started_at").
		Where("user_id = ? AND started_at IS NOT NULL", userID).
		Order("started_at DESC").
		First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	if d.StartedAt == nil {
		return time.Time{}, nil
	}
	return *d.StartedAt, nil
}

// CountStartedSince 统计 since 之后开赛的场次；userID=0 表示全站统计。
func CountStartedSince(userID int64, since time.Time) (int64, error) {
	var count int64
	query := dao.Db.Model(&model.CyberDebate{}).
		Where("started_at IS NOT NULL AND started_at >= ?", since)
	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	}
	err := query.Count(&count).Error
	return count, err
}

// CleanupExpiredDrafts 清理 before 之前创建且从未开始的草稿（消息保存在行内 JSON，随行删除）。
func CleanupExpiredDrafts(before time.Time) (int, error) {
	var ids []string
	err := dao.Db.Model(&model.CyberDebate{}).
		Where("status = ? AND created_at < ?", model.CyberDebateStatusDraft, before).
		Limit(200).
		Pluck("id", &ids).Error
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res := dao.Db.Where("id IN ?", ids).Delete(&model.CyberDebate{})
	if res.Error != nil {
		return 0, res.Error
	}
	return int(res.RowsAffected), nil
}

func GetDebate(id string) (*model.CyberDebate, error) {
	var d model.CyberDebate
	err := dao.Db.Where("id = ?", id).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	decodeResult(&d)
	return &d, nil
}

func ListMessages(debateID string) ([]model.CyberDebateMessage, error) {
	var d model.CyberDebate
	err := dao.Db.Select("id, messages").Where("id = ?", debateID).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return make([]model.CyberDebateMessage, 0), nil
	}
	if err != nil {
		return nil, err
	}
	return d.MessageList(), nil
}

// InsertMessage 把一条消息追加到比赛行的 messages JSON 中，并回填消息序号 ID。
func InsertMessage(m *model.CyberDebateMessage) error {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	return dao.Db.Transaction(func(tx *gorm.DB) error {
		var d model.CyberDebate
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id, messages").
			Where("id = ?", m.DebateID).
			First(&d).Error; err != nil {
			return err
		}
		list := d.MessageList()
		var maxID int64
		for _, item := range list {
			if item.ID > maxID {
				maxID = item.ID
			}
		}
		m.ID = maxID + 1
		list = append(list, *m)
		return tx.Model(&model.CyberDebate{}).
			Where("id = ?", m.DebateID).
			UpdateColumn("messages", model.EncodeDebateMessages(list)).Error
	})
}

func SetRunning(id string) error {
	return dao.Db.Model(&model.CyberDebate{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     model.CyberDebateStatusRunning,
			"stage":      "准备开场",
			"started_at": gorm.Expr("COALESCE(started_at, ?)", time.Now()),
		}).Error
}

func SetStage(id, stage string) error {
	return dao.Db.Model(&model.CyberDebate{}).Where("id = ?", id).Update("stage", stage).Error
}

func SetFinished(id, status, stage, resultJSON string) error {
	updates := map[string]any{
		"status":      status,
		"stage":       stage,
		"finished_at": time.Now(),
	}
	if resultJSON != "" {
		updates["result_json"] = resultJSON
	}
	return dao.Db.Model(&model.CyberDebate{}).Where("id = ?", id).Updates(updates).Error
}

func DeleteDebate(id string) error {
	res := dao.Db.Where("id = ?", id).Delete(&model.CyberDebate{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func EncodeResult(v *model.CyberDebateVerdict) (string, error) {
	if v == nil {
		return "", nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// RecoverStaleRuns 在服务启动时把上次进程遗留的 running 比赛标记为中断，避免永久卡在进行中。
func RecoverStaleRuns() error {
	return dao.Db.Model(&model.CyberDebate{}).
		Where("status = ?", model.CyberDebateStatusRunning).
		Updates(map[string]any{
			"status":      model.CyberDebateStatusFailed,
			"stage":       "比赛中断",
			"finished_at": time.Now(),
		}).Error
}
