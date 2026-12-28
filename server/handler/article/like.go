package article

import (
	api "blog/api/article"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	"blog/helper"
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ToggleLike 切换当前登录用户对某篇文章的点赞状态：未点赞则点赞，已点赞则取消。
// 请求示例：POST /article/1/like（需要登录）
// 响应 data：{"liked":true,"like_count":13}
func (frontHandler) ToggleLike(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, 1, "请先登录")
		return
	}

	var req api.ToggleLikeReq
	var err error
	req.ArticleID, err = strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || req.ArticleID <= 0 {
		helper.Error(c, 1, "文章 ID 不合法")
		return
	}

	id := req.ArticleID
	liked := false
	likeCount := int32(0)

	// 在事务中锁定文章行后读改写 liked_user_ids JSON，避免并发点赞互相覆盖。
	err = dao.Db.Transaction(func(tx *gorm.DB) error {
		var article model.Article
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id, liked_user_ids").
			Where("id = ? AND status = ?", id, model.ArticleStatusPublished).
			First(&article).Error; err != nil {
			return err
		}
		userIDs := article.LikedUserIDList()
		next := make([]int64, 0, len(userIDs)+1)
		for _, uid := range userIDs {
			if uid == info.UID {
				liked = false
				continue
			}
			next = append(next, uid)
		}
		if !model.ContainsInt64(userIDs, info.UID) {
			liked = true
			next = append(next, info.UID)
		}
		likeCount = int32(len(next))
		return tx.Model(&model.Article{}).
			Where("id = ?", id).
			UpdateColumn("liked_user_ids", model.EncodeInt64JSON(next)).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "文章不存在")
			return
		}
		helper.Error(c, 1, "操作失败，请稍后重试")
		return
	}

	msg := "点赞成功"
	if !liked {
		msg = "已取消点赞"
	}
	helper.Success(c, api.ToggleLikeResp{Liked: liked, LikeCount: likeCount}, msg)
}
