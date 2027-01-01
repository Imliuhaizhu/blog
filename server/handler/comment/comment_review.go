package comment

import (
	"blog/dao"
	"blog/dao/model"
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

const (
	reviewWorkerCount = 2
	reviewQueueSize   = 100
	reviewScanEvery   = 10 * time.Second
	reviewScanBatch   = 20
)

// commentReviewWorker 是评论 AI 审阅的进程内异步执行器：
// 创建评论时立即入队，同时定时扫描 status=0 且 ai_status=0 的待审评论补偿漏掉的任务。
type commentReviewWorker struct {
	queue    chan int64
	inFlight sync.Map
	once     sync.Once
}

var defaultReviewWorker = &commentReviewWorker{
	queue: make(chan int64, reviewQueueSize),
}

// Start 启动审阅协程与补偿扫描，重复调用是安全的。
func Start(ctx context.Context) {
	defaultReviewWorker.once.Do(func() {
		for i := 0; i < reviewWorkerCount; i++ {
			go defaultReviewWorker.loop(ctx)
		}
		go defaultReviewWorker.scanLoop(ctx)
		go storageCleanupLoop(ctx)
		go cyberDebateDraftCleanupLoop(ctx)
	})
}

// Enqueue 把评论 ID 放入审阅队列，队列满时丢弃，由定时扫描兜底。
func Enqueue(commentID int64) {
	if commentID <= 0 {
		return
	}
	select {
	case defaultReviewWorker.queue <- commentID:
	default:
	}
}

func (w *commentReviewWorker) loop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case commentID := <-w.queue:
			w.process(ctx, commentID)
		}
	}
}

func (w *commentReviewWorker) scanLoop(ctx context.Context) {
	w.scan(ctx)
	ticker := time.NewTicker(reviewScanEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.scan(ctx)
		}
	}
}

func (w *commentReviewWorker) scan(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	var ids []int64
	err := dao.Db.Model(&model.Comment{}).
		Where("status = ? AND ai_status = ?", model.CommentStatusPending, model.CommentAIStatusPending).
		Order("id ASC").
		Limit(reviewScanBatch).
		Pluck("id", &ids).Error
	if err != nil {
		log.Printf("扫描待审阅评论失败: %v", err)
		return
	}
	for _, id := range ids {
		Enqueue(id)
	}
}

func (w *commentReviewWorker) process(ctx context.Context, commentID int64) {
	if _, loaded := w.inFlight.LoadOrStore(commentID, struct{}{}); loaded {
		return
	}
	defer w.inFlight.Delete(commentID)

	var comment model.Comment
	if err := dao.Db.First(&comment, commentID).Error; err != nil {
		return
	}
	if comment.Status != model.CommentStatusPending || comment.AIStatus != model.CommentAIStatusPending {
		return
	}

	settings := LoadAIReviewSettings()
	var article model.Article
	_ = dao.Db.Select("id, title").First(&article, comment.ArticleID).Error

	// 本地确定性规则预检：命中链接、联系方式、敏感词、恶意代码、刷屏等直接转人工复核，
	// 不调用 AI，避免提示词注入绕过审核并节省 token。
	if hit, reason := PrecheckComment(comment.Content); hit {
		reason = truncateRunes(reason, 480)
		now := time.Now()
		updates := map[string]any{
			"ai_status":      model.CommentAIStatusDoubtful,
			"ai_reason":      reason,
			"ai_reviewed_at": now,
		}
		if err := dao.Db.Model(&model.Comment{}).
			Where("id = ? AND status = ? AND ai_status = ?", commentID, model.CommentStatusPending, model.CommentAIStatusPending).
			Updates(updates).Error; err != nil {
			log.Printf("保存规则预检结果失败 comment_id=%d: %v", commentID, err)
			return
		}
		recordReviewLog(model.CommentReviewLog{
			CommentID:    commentID,
			Source:       model.CommentReviewSourceRule,
			Decision:     model.CommentReviewDecisionDoubt,
			ResultStatus: model.CommentAIStatusDoubtful,
			Reason:       reason,
			CreatedAt:    now,
		})
		return
	}

	// 全局 AI 审阅额度（近 24 小时调用次数上限）：按审核日志统计真正发起的 AI 调用次数，
	// 超限后不再调用模型，直接转人工审核。
	var recentCalls int64
	if err := dao.Db.Model(&model.CommentReviewLog{}).
		Where("created_at >= DATE_SUB(NOW(), INTERVAL 24 HOUR) AND source = ?", model.CommentReviewSourceAI).
		Count(&recentCalls).Error; err == nil && recentCalls >= int64(settings.DailyMaxReviews) {
		reason := fmt.Sprintf("已达每日 AI 审阅额度（%d 次/24小时），请人工审核", settings.DailyMaxReviews)
		now := time.Now()
		updates := map[string]any{
			"ai_status":      model.CommentAIStatusFailed,
			"ai_reason":      reason,
			"ai_reviewed_at": now,
		}
		if updateErr := dao.Db.Model(&model.Comment{}).
			Where("id = ? AND status = ? AND ai_status = ?", commentID, model.CommentStatusPending, model.CommentAIStatusPending).
			Updates(updates).Error; updateErr != nil {
			log.Printf("保存审阅额度限制状态失败 comment_id=%d: %v", commentID, updateErr)
			return
		}
		recordReviewLog(model.CommentReviewLog{
			CommentID:    commentID,
			Source:       model.CommentReviewSourceQuota,
			Decision:     model.CommentReviewDecisionFailed,
			ResultStatus: model.CommentAIStatusFailed,
			Reason:       reason,
			CreatedAt:    now,
		})
		return
	}

	reviewCtx, cancel := context.WithTimeout(ctx, settings.DeepSeek.Timeout)
	defer cancel()
	startedAt := time.Now()
	result, err := ReviewComment(reviewCtx, settings, article.Title, comment.Content)
	latency := time.Since(startedAt)
	now := time.Now()

	if err != nil {
		// 审阅失败：status 保持待审，ai_status=3，ai_reason 记录失败原因，等待人工处理或重新审阅。
		reason := truncateRunes("AI 审阅失败："+err.Error(), 480)
		updates := map[string]any{
			"ai_status":      model.CommentAIStatusFailed,
			"ai_reason":      reason,
			"ai_reviewed_at": now,
		}
		if updateErr := dao.Db.Model(&model.Comment{}).
			Where("id = ? AND status = ? AND ai_status = ?", commentID, model.CommentStatusPending, model.CommentAIStatusPending).
			Updates(updates).Error; updateErr != nil {
			log.Printf("保存评论审阅失败状态出错 comment_id=%d: %v", commentID, updateErr)
		}
		recordReviewLog(model.CommentReviewLog{
			CommentID:    commentID,
			Source:       model.CommentReviewSourceAI,
			Model:        settings.DeepSeek.Model,
			Decision:     model.CommentReviewDecisionFailed,
			ResultStatus: model.CommentAIStatusFailed,
			Reason:       reason,
			Success:      false,
			Error:        truncateRunes(err.Error(), 500),
			LatencyMs:    int32(latency.Milliseconds()),
			CreatedAt:    now,
		})
		return
	}

	updates := map[string]any{"ai_reviewed_at": now}
	decision := model.CommentReviewDecisionPass
	resultStatus := model.CommentAIStatusReviewed
	reason := result.Reason
	switch result.Decision {
	case DecisionPass:
		// 审阅通过：直接发布，同时保留通过理由便于后续追溯。
		if reason == "" {
			reason = "AI 审阅通过，未发现明显风险"
		}
		updates["status"] = model.CommentStatusPublished
		updates["ai_status"] = model.CommentAIStatusReviewed
		updates["ai_reason"] = truncateRunes(reason, 480)
	case DecisionDoubt:
		// 审阅存疑：保持待审，交给后台人工复核。
		updates["ai_status"] = model.CommentAIStatusDoubtful
		updates["ai_reason"] = truncateRunes(result.Reason, 480)
		decision = model.CommentReviewDecisionDoubt
		resultStatus = model.CommentAIStatusDoubtful
	case DecisionReject:
		// 审阅驳回：直接标记驳回并记录理由。
		updates["status"] = model.CommentStatusRejected
		updates["ai_status"] = model.CommentAIStatusReviewed
		updates["ai_reason"] = truncateRunes(result.Reason, 480)
		decision = model.CommentReviewDecisionReject
	}

	// 只更新仍处于待审、待审阅状态的评论，避免覆盖管理员期间的人工决定。
	if err := dao.Db.Model(&model.Comment{}).
		Where("id = ? AND status = ? AND ai_status = ?", commentID, model.CommentStatusPending, model.CommentAIStatusPending).
		Updates(updates).Error; err != nil {
		log.Printf("保存评论审阅结果失败 comment_id=%d: %v", commentID, err)
		return
	}
	recordReviewLog(model.CommentReviewLog{
		CommentID:        commentID,
		Source:           model.CommentReviewSourceAI,
		Model:            result.Model,
		Decision:         decision,
		ResultStatus:     resultStatus,
		Reason:           truncateRunes(reason, 480),
		Success:          true,
		LatencyMs:        int32(latency.Milliseconds()),
		PromptTokens:     result.PromptTokens,
		CompletionTokens: result.CompletionTokens,
		CreatedAt:        now,
	})
}

// recordReviewLog 写入一条评论审核日志，失败只记日志，不影响主流程。
func recordReviewLog(entry model.CommentReviewLog) {
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if err := dao.Db.Create(&entry).Error; err != nil {
		log.Printf("写入评论审核日志失败 comment_id=%d: %v", entry.CommentID, err)
	}
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}
