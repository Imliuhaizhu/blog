package article

import (
	api "blog/api/article"
	"blog/dao"
	"blog/dao/model"
)

func articleItemFromModel(item model.Article, author string, likeCount int32) api.ArticleItem {
	return api.ArticleItem{
		ID:         item.ID,
		CategoryID: item.CategoryID,
		Author:     author,
		UserID:     item.UserID,
		CreatedAt:  item.CreatedAt,
		Title:      item.Title,
		Content:    item.Content,
		Status:     item.Status,
		ViewCount:  item.ViewCount,
		LikeCount:  likeCount,
	}
}

// loadAuthorNames 批量查询作者昵称，作者展示名统一来自 user 表，避免文章表冗余存储。
func loadAuthorNames(articles []model.Article) (map[int64]string, error) {
	names := make(map[int64]string, len(articles))
	ids := make([]int64, 0, len(articles))
	seen := make(map[int64]struct{}, len(articles))
	for _, item := range articles {
		if _, ok := seen[item.UserID]; ok {
			continue
		}
		seen[item.UserID] = struct{}{}
		ids = append(ids, item.UserID)
	}
	if len(ids) == 0 {
		return names, nil
	}
	var users []model.User
	if err := dao.Db.Table(model.TableNameUser).
		Select("id, nickname").
		Where("id IN ?", ids).
		Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		names[user.ID] = user.Nickname
	}
	return names, nil
}

// loadLikeCounts 从 article_like 表按文章分组统计点赞数，没有点赞的文章不在返回的 map 中。
func loadLikeCounts(articles []model.Article) (map[int64]int32, error) {
	counts := make(map[int64]int32, len(articles))
	ids := make([]int64, 0, len(articles))
	for _, item := range articles {
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		return counts, nil
	}
	var rows []struct {
		ArticleID int64
		LikeCount int32
	}
	if err := dao.Db.Model(&model.ArticleLike{}).
		Select("article_id, COUNT(*) AS like_count").
		Where("article_id IN ?", ids).
		Group("article_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.ArticleID] = row.LikeCount
	}
	return counts, nil
}

// loadTagsByArticle 通过 article_tag 关联表批量查询文章标签，按标签 ID 升序分组返回。
func loadTagsByArticle(articles []model.Article) (map[int64][]api.TagItem, error) {
	result := make(map[int64][]api.TagItem, len(articles))
	ids := make([]int64, 0, len(articles))
	for _, item := range articles {
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		return result, nil
	}
	var rows []struct {
		ArticleID int64
		TagID     int64
		TagName   string
	}
	if err := dao.Db.Table(model.TableNameArticleTag).
		Select("article_tag.article_id, tag.id AS tag_id, tag.name AS tag_name").
		Joins("JOIN `tag` ON `tag`.id = article_tag.tag_id").
		Where("article_tag.article_id IN ?", ids).
		Order("article_tag.article_id ASC, article_tag.tag_id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ArticleID] = append(result[row.ArticleID], api.TagItem{ID: row.TagID, Name: row.TagName})
	}
	return result, nil
}

// loadTagIDsByArticle 查询单篇文章关联的标签 ID 列表，按标签 ID 升序返回。
func loadTagIDsByArticle(articleID int64) ([]int64, error) {
	tagIDs := make([]int64, 0)
	err := dao.Db.Model(&model.ArticleTag{}).
		Where("article_id = ?", articleID).
		Order("tag_id ASC").
		Pluck("tag_id", &tagIDs).Error
	return tagIDs, err
}
