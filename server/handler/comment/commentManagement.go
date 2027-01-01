package comment

import (
	api "blog/api/comment"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	"blog/helper"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// manualReviewReason 是管理员人工处理评论时写入 ai_reason 的前缀。
const manualReviewReason = "管理员人工审核"

const maxAIReasonRunes = 500

// Index 分页查询所有用户的评论，支持按评论内容或评论用户昵称模糊搜索，
// 并可按评论状态、AI 审阅状态筛选。
//
// 接口契约：
//
//	GET /admin/comment/list?page=1&pageSize=10&keyword=go&status=0&ai_status=2
//	响应 data：{"list":[{id,article_id,article_title,user_id,account,nickname,content,status,ai_status,ai_reason,ai_reviewed_at,created_at}],"total":总条数}
func (adminHandler) Index(c *gin.Context) {
	var req api.AdminCommentListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.Error(c, 1, "查询参数格式不正确")
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 10 {
		req.PageSize = 10
	}

	// 评论表只存 user_id 和 article_id，用户昵称与文章标题通过关联查询补全。
	query := dao.Db.Table(model.TableNameComment + " AS c").
		Joins("JOIN `user` AS u ON u.id = c.user_id").
		Joins("LEFT JOIN article AS a ON a.id = c.article_id")

	if keyword := strings.TrimSpace(req.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		// user_id 就是注册时生成的十位数字账号，昵称可随时修改，按账号搜索才能准确定位用户。
		query = query.Where("(c.content LIKE ? OR u.nickname LIKE ? OR CAST(c.user_id AS TEXT) LIKE ?)", like, like, like)
	}
	if statusRaw := strings.TrimSpace(req.Status); statusRaw != "" {
		status, err := strconv.Atoi(statusRaw)
		if err != nil || status < int(model.CommentStatusPending) || status > int(model.CommentStatusRejected) {
			helper.Error(c, 1, "评论状态不合法")
			return
		}
		query = query.Where("c.status = ?", status)
	}
	if aiStatusRaw := strings.TrimSpace(req.AIStatus); aiStatusRaw != "" {
		aiStatus, err := strconv.Atoi(aiStatusRaw)
		if err != nil || aiStatus < int(model.CommentAIStatusPending) || aiStatus > int(model.CommentAIStatusFailed) {
			helper.Error(c, 1, "AI 审阅状态不合法")
			return
		}
		query = query.Where("c.ai_status = ?", aiStatus)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		log.Printf("统计后台评论总数失败: %v", err)
		helper.Error(c, 1, "获取评论列表失败，请稍后重试")
		return
	}

	list := make([]api.AdminCommentItem, 0)
	offset := (req.Page - 1) * req.PageSize
	if err := query.
		Select("c.id, c.article_id, COALESCE(a.title, '') AS article_title, c.user_id, CAST(c.user_id AS TEXT) AS account, u.nickname, c.content, " +
			"c.status, c.ai_status, c.ai_reason, c.ai_reviewed_at, c.created_at").
		Order("c.id DESC").
		Limit(req.PageSize).
		Offset(offset).
		Scan(&list).Error; err != nil {
		log.Printf("查询后台评论列表失败: %v", err)
		helper.Error(c, 1, "获取评论列表失败，请稍后重试")
		return
	}

	helper.Success(c, api.AdminCommentListResp{List: list, Total: int(total)}, "获取评论列表成功")
}

// Stats 返回评论审阅概览：
//   - pending / doubtful / review_failed 是当前待人工处理的三种状态（status=0）；
//   - reviewed_total / passed / rejected 是全部评论的审核结果统计：
//     reviewed_total = 已被 AI 审阅过的评论数（ai_status 非待审阅）；
//     passed = 已发布评论数；rejected = 已驳回评论数。
//
// 接口契约：
//
//	GET /admin/comment/review/stats
//	响应 data：{pending,doubtful,review_failed,reviewed_total,passed,rejected,ai_mode}
func (adminHandler) Stats(c *gin.Context) {
	var pending, doubtful, failed, reviewedTotal, passed, rejected int64
	if err := dao.Db.Model(&model.Comment{}).
		Where("status = ? AND ai_status = ?", model.CommentStatusPending, model.CommentAIStatusPending).
		Count(&pending).Error; err != nil {
		helper.Error(c, 1, "获取审阅统计失败")
		return
	}
	if err := dao.Db.Model(&model.Comment{}).
		Where("status = ? AND ai_status = ?", model.CommentStatusPending, model.CommentAIStatusDoubtful).
		Count(&doubtful).Error; err != nil {
		helper.Error(c, 1, "获取审阅统计失败")
		return
	}
	if err := dao.Db.Model(&model.Comment{}).
		Where("status = ? AND ai_status = ?", model.CommentStatusPending, model.CommentAIStatusFailed).
		Count(&failed).Error; err != nil {
		helper.Error(c, 1, "获取审阅统计失败")
		return
	}
	if err := dao.Db.Model(&model.Comment{}).
		Where("ai_status IN ?", []int8{model.CommentAIStatusReviewed, model.CommentAIStatusDoubtful, model.CommentAIStatusFailed}).
		Count(&reviewedTotal).Error; err != nil {
		helper.Error(c, 1, "获取审阅统计失败")
		return
	}
	if err := dao.Db.Model(&model.Comment{}).
		Where("status = ?", model.CommentStatusPublished).
		Count(&passed).Error; err != nil {
		helper.Error(c, 1, "获取审阅统计失败")
		return
	}
	if err := dao.Db.Model(&model.Comment{}).
		Where("status = ?", model.CommentStatusRejected).
		Count(&rejected).Error; err != nil {
		helper.Error(c, 1, "获取审阅统计失败")
		return
	}

	helper.Success(c, api.AdminCommentStatsResp{
		Pending:       pending,
		Doubtful:      doubtful,
		ReviewFailed:  failed,
		ReviewedTotal: reviewedTotal,
		Passed:        passed,
		Rejected:      rejected,
		AIMode:        "deepseek",
	}, "获取审阅统计成功")
}

// UpdateStatus 人工审核评论：通过（status=1）或驳回（status=2），可同时自定义审核理由。
//
// 接口契约：
//
//	PUT /admin/comment/:id/status  {"status":1,"reason":"可选的自定义审核理由"}
func (adminHandler) UpdateStatus(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		helper.Error(c, 1, "评论 ID 不合法")
		return
	}

	var req api.AdminCommentStatusReq
	req.ID = id
	if err := c.ShouldBindJSON(&req); err != nil ||
		(req.Status != model.CommentStatusPublished && req.Status != model.CommentStatusRejected) {
		helper.Error(c, 1, "评论状态不合法")
		return
	}
	customReason := ""
	if req.Reason != nil {
		var msg string
		customReason, msg = normalizeReviewReason(*req.Reason)
		if msg != "" {
			helper.Error(c, 1, msg)
			return
		}
	}

	var comment model.Comment
	if err := dao.Db.Select("id, ai_reason").First(&comment, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "评论不存在")
			return
		}
		helper.Error(c, 1, "获取评论失败，请稍后重试")
		return
	}

	// 人工通过/驳回后统一标记为已审阅，避免评论仍显示待审阅或存疑。
	updates := map[string]any{
		"status":         req.Status,
		"ai_status":      model.CommentAIStatusReviewed,
		"ai_reviewed_at": time.Now(),
	}
	decision := model.CommentReviewDecisionPublished
	defaultReason := manualReviewReason + "：通过"
	if req.Status == model.CommentStatusRejected {
		decision = model.CommentReviewDecisionRejected
		defaultReason = manualReviewReason + "：驳回"
	}
	reasonForLog := strings.TrimSpace(comment.AIReason)
	if customReason != "" {
		// 管理员在审核弹窗中编辑了理由，以管理员填写的内容为准。
		updates["ai_reason"] = customReason
		reasonForLog = customReason
	} else if reasonForLog == "" {
		// 没有自定义理由且原评论没有理由时，补充默认人工审核说明；原理由非空则沿用上一次理由。
		updates["ai_reason"] = defaultReason
		reasonForLog = defaultReason
	}
	if err := dao.Db.Model(&model.Comment{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		helper.Error(c, 1, "更新评论状态失败")
		return
	}
	recordReviewLog(model.CommentReviewLog{
		CommentID:    id,
		Source:       model.CommentReviewSourceManual,
		ReviewerID:   reviewerIDOf(c),
		Decision:     decision,
		ResultStatus: model.CommentAIStatusReviewed,
		Reason:       reasonForLog,
	})
	msg := "评论已通过"
	if req.Status == model.CommentStatusRejected {
		msg = "评论已驳回"
	}
	helper.Success(c, api.AdminCommentStatusResp{ID: id, Status: req.Status}, msg)
}

// UpdateReason 单独修改某条评论上一次的审核理由，不改变评论状态与审阅状态。
//
// 接口契约：
//
//	PUT /admin/comment/:id/reason  {"reason":"新的审核理由"}
func (adminHandler) UpdateReason(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		helper.Error(c, 1, "评论 ID 不合法")
		return
	}

	var req api.AdminCommentReasonReq
	req.ID = id
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "审核理由参数格式不正确")
		return
	}
	reason, msg := normalizeReviewReason(req.Reason)
	if msg != "" {
		helper.Error(c, 1, msg)
		return
	}
	if reason == "" {
		helper.Error(c, 1, "审核理由不能为空")
		return
	}

	var comment model.Comment
	if err := dao.Db.Select("id").First(&comment, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "评论不存在")
			return
		}
		helper.Error(c, 1, "获取评论失败，请稍后重试")
		return
	}

	if err := dao.Db.Model(&model.Comment{}).
		Where("id = ?", id).
		Update("ai_reason", reason).Error; err != nil {
		helper.Error(c, 1, "修改审核理由失败")
		return
	}
	helper.Success(c, api.AdminCommentReasonResp{ID: id, Reason: reason}, "修改审核理由成功")
}

// Batch 批量操作评论：批量通过、批量驳回或批量删除。
// 通过/驳回时 reason 为空表示沿用每条评论上一次的理由（没有理由则补充默认人工审核说明），
// 传入 reason 表示统一重写为管理员填写的理由；删除不需要理由。
//
// 接口契约：
//
//	POST /admin/comment/batch  {"ids":[1,2],"action":"approve|reject|delete","reason":"可选"}
func (adminHandler) Batch(c *gin.Context) {
	var req api.AdminCommentBatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "批量操作参数格式不正确")
		return
	}
	if len(req.IDs) == 0 {
		helper.Error(c, 1, "请选择要操作的评论")
		return
	}
	seen := make(map[int64]struct{}, len(req.IDs))
	ids := make([]int64, 0, len(req.IDs))
	for _, id := range req.IDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		helper.Error(c, 1, "评论 ID 不合法")
		return
	}
	if len(ids) > 100 {
		helper.Error(c, 1, "一次最多操作 100 条评论")
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "delete":
		var affected int64
		err := dao.Db.Transaction(func(tx *gorm.DB) error {
			result := tx.Where("id IN ?", ids).Delete(&model.Comment{})
			if result.Error != nil {
				return result.Error
			}
			affected = result.RowsAffected
			return nil
		})
		if err != nil {
			log.Printf("批量删除评论失败 ids=%v: %v", ids, err)
			helper.Error(c, 1, "批量删除评论失败，请稍后重试")
			return
		}
		if affected == 0 {
			helper.Error(c, 1, "评论不存在")
			return
		}
		helper.Success(c, api.AdminCommentBatchResp{Count: affected}, fmt.Sprintf("已删除 %d 条评论", affected))
	case "approve", "reject":
		customReason := ""
		if req.Reason != nil {
			var msg string
			customReason, msg = normalizeReviewReason(*req.Reason)
			if msg != "" {
				helper.Error(c, 1, msg)
				return
			}
		}
		status := model.CommentStatusPublished
		defaultReason := manualReviewReason + "：通过"
		msg := "已通过"
		if action == "reject" {
			status = model.CommentStatusRejected
			defaultReason = manualReviewReason + "：驳回"
			msg = "已驳回"
		}
		updates := map[string]any{
			"status":         status,
			"ai_status":      model.CommentAIStatusReviewed,
			"ai_reviewed_at": time.Now(),
		}
		if customReason != "" {
			updates["ai_reason"] = customReason
		} else {
			// 沿用上一次理由：仅在原理由为空时补充默认人工审核说明。
			updates["ai_reason"] = gorm.Expr(
				"CASE WHEN ai_reason IS NULL OR TRIM(ai_reason) = '' THEN ? ELSE ai_reason END",
				defaultReason,
			)
		}
		result := dao.Db.Model(&model.Comment{}).Where("id IN ?", ids).Updates(updates)
		if result.Error != nil {
			helper.Error(c, 1, "批量审核评论失败")
			return
		}
		if result.RowsAffected == 0 {
			helper.Error(c, 1, "评论不存在")
			return
		}
		decision := model.CommentReviewDecisionPublished
		if status == model.CommentStatusRejected {
			decision = model.CommentReviewDecisionRejected
		}
		logReason := customReason
		if logReason == "" {
			logReason = defaultReason
		}
		reviewerID := reviewerIDOf(c)
		for _, id := range ids {
			recordReviewLog(model.CommentReviewLog{
				CommentID:    id,
				Source:       model.CommentReviewSourceManual,
				ReviewerID:   reviewerID,
				Decision:     decision,
				ResultStatus: model.CommentAIStatusReviewed,
				Reason:       logReason,
			})
		}
		helper.Success(c, api.AdminCommentBatchResp{Count: result.RowsAffected, Status: status}, fmt.Sprintf("%s %d 条评论", msg, result.RowsAffected))
	default:
		helper.Error(c, 1, "批量操作类型不合法")
	}
}

// normalizeReviewReason 去首尾空格并校验审核理由长度。
func normalizeReviewReason(raw string) (string, string) {
	reason := strings.TrimSpace(raw)
	if utf8.RuneCountInString(reason) > maxAIReasonRunes {
		return "", "审核理由不能超过 500 个字符"
	}
	return reason, ""
}

// ReReview 将评论转入人工重新审阅：重置为待审并标记审阅存疑，不调用 AI，
// 由管理员人工通过或驳回。
//
// 接口契约：
//
//	POST /admin/comment/:id/review
func (adminHandler) ReReview(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		helper.Error(c, 1, "评论 ID 不合法")
		return
	}

	var comment model.Comment
	if err := dao.Db.Select("id").First(&comment, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "评论不存在")
			return
		}
		helper.Error(c, 1, "获取评论失败，请稍后重试")
		return
	}

	updates := map[string]any{
		"status":         model.CommentStatusPending,
		"ai_status":      model.CommentAIStatusDoubtful,
		"ai_reason":      "管理员转入人工审阅，等待人工复核",
		"ai_reviewed_at": time.Now(),
	}
	if err := dao.Db.Model(&model.Comment{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		helper.Error(c, 1, "转入人工审阅失败")
		return
	}
	recordReviewLog(model.CommentReviewLog{
		CommentID:    id,
		Source:       model.CommentReviewSourceManual,
		ReviewerID:   reviewerIDOf(c),
		Decision:     model.CommentReviewDecisionReReview,
		ResultStatus: model.CommentAIStatusDoubtful,
		Reason:       "管理员转入人工审阅，等待人工复核",
	})
	helper.Success(c, api.AdminCommentReReviewResp{ID: id}, "已转入人工审阅")
}

// reviewerIDOf 取出当前后台操作的管理员 ID，用于写入审核日志；取不到时返回 nil。
func reviewerIDOf(c *gin.Context) *int64 {
	info, ok := auth.Get(c)
	if !ok || info.UID <= 0 {
		return nil
	}
	uid := info.UID
	return &uid
}

// Delete 管理员删除任意一条评论。
//
// 接口契约：
//
//	DELETE /admin/comment/:id
func (adminHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		helper.Error(c, 1, "评论 ID 不合法")
		return
	}

	var deleted int64
	err = dao.Db.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("id = ?", id).Delete(&model.Comment{})
		if result.Error != nil {
			return result.Error
		}
		deleted = result.RowsAffected
		return nil
	})
	if err != nil {
		log.Printf("删除评论失败 comment_id=%d: %v", id, err)
		helper.Error(c, 1, "删除评论失败，请稍后重试")
		return
	}
	if deleted == 0 {
		helper.Error(c, 1, "评论不存在")
		return
	}

	helper.Success(c, api.AdminCommentDeleteResp{}, "删除评论成功")
}
