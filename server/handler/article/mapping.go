package article

import (
	api "blog/api/article"
	"blog/dao"
	"blog/dao/model"
	"sort"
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

func tagItemsFromModel(tags []model.Tag) []api.TagItem {
	items := make([]api.TagItem, 0, len(tags))
	for _, tag := range tags {
		items = append(items, api.TagItem{ID: tag.ID, Name: tag.Name})
	}
	return items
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

// loadLikeCounts 从文章行的 liked_user_ids JSON 列表计算每篇文章的点赞数。
func loadLikeCounts(articles []model.Article) map[int64]int32 {
	counts := make(map[int64]int32, len(articles))
	for _, item := range articles {
		counts[item.ID] = int32(len(item.LikedUserIDList()))
	}
	return counts
}

// loadTagsByArticle 根据一批文章的 tag_ids 批量查询标签，按标签 ID 升序分组返回。
func loadTagsByArticle(articles []model.Article) (map[int64][]api.TagItem, error) {
	result := make(map[int64][]api.TagItem, len(articles))
	allTagIDs := make([]int64, 0)
	seen := make(map[int64]struct{})
	tagIDsByArticle := make(map[int64][]int64, len(articles))
	for _, item := range articles {
		ids := item.TagIDList()
		tagIDsByArticle[item.ID] = ids
		for _, tagID := range ids {
			if _, ok := seen[tagID]; ok {
				continue
			}
			seen[tagID] = struct{}{}
			allTagIDs = append(allTagIDs, tagID)
		}
	}
	if len(allTagIDs) == 0 {
		return result, nil
	}
	var tags []model.Tag
	if err := dao.Db.Table(model.TableNameTag).
		Select("id, name").
		Where("id IN ?", allTagIDs).
		Find(&tags).Error; err != nil {
		return nil, err
	}
	tagByID := make(map[int64]model.Tag, len(tags))
	for _, tag := range tags {
		tagByID[tag.ID] = tag
	}
	for articleID, ids := range tagIDsByArticle {
		list := make([]api.TagItem, 0, len(ids))
		sortedIDs := append([]int64(nil), ids...)
		sort.Slice(sortedIDs, func(i, j int) bool { return sortedIDs[i] < sortedIDs[j] })
		for _, tagID := range sortedIDs {
			if tag, ok := tagByID[tagID]; ok {
				list = append(list, api.TagItem{ID: tag.ID, Name: tag.Name})
			}
		}
		result[articleID] = list
	}
	return result, nil
}
