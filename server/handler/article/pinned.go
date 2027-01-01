package article

import (
	api "blog/api/article"
	"blog/dao"
	"blog/dao/model"
	"blog/helper"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// GetPinnedArticles 按个人资料里保存的顺序返回站点管理员设置的置顶文章，
// 并补全分类、摘要、浏览量和标签，供首页“个人置顶”卡片展示。
// 请求示例：GET /get_pinned_articles（无需登录）
func (frontHandler) GetPinnedArticles(c *gin.Context) {
	list := make([]api.PinnedArticleItem, 0)

	ids := loadPinnedArticleIDs()
	if len(ids) == 0 {
		helper.Success(c, api.PinnedArticlesResp{List: list}, "获取置顶文章成功")
		return
	}

	articles := make([]model.Article, 0, len(ids))
	if err := dao.Db.Select("id, user_id, title, category_id, content, created_at, view_count").
		Where("id IN ? AND status = ?", ids, model.ArticleStatusPublished).
		Find(&articles).Error; err != nil {
		helper.Error(c, 1, "获取置顶文章失败")
		return
	}
	authors, err := loadAuthorNames(articles)
	if err != nil {
		helper.Error(c, 1, "获取置顶文章失败")
		return
	}
	byID := make(map[int64]model.Article, len(articles))
	categoryIDs := make([]int64, 0, len(articles))
	for _, item := range articles {
		byID[item.ID] = item
		categoryIDs = append(categoryIDs, item.CategoryID)
	}

	categoryNames := make(map[int64]string, len(categoryIDs))
	if len(categoryIDs) > 0 {
		categories := make([]model.Category, 0, len(categoryIDs))
		if err := dao.Db.Select("id, name").
			Where("id IN ?", categoryIDs).
			Find(&categories).Error; err != nil {
			helper.Error(c, 1, "获取置顶文章失败")
			return
		}
		for _, item := range categories {
			categoryNames[item.ID] = item.Name
		}
	}

	tagItems, err := loadTagsByArticle(articles)
	if err != nil {
		helper.Error(c, 1, "获取置顶文章失败")
		return
	}
	tagsByArticle := make(map[int64][]api.PinnedArticleTag, len(articles))
	for articleID, items := range tagItems {
		tags := make([]api.PinnedArticleTag, 0, len(items))
		for _, item := range items {
			tags = append(tags, api.PinnedArticleTag{ID: item.ID, Name: item.Name})
		}
		tagsByArticle[articleID] = tags
	}

	for _, id := range ids {
		article, ok := byID[id]
		if !ok {
			continue
		}
		tags := tagsByArticle[article.ID]
		if tags == nil {
			tags = make([]api.PinnedArticleTag, 0)
		}
		list = append(list, api.PinnedArticleItem{
			ID:           article.ID,
			Title:        article.Title,
			Author:       authors[article.UserID],
			CategoryID:   article.CategoryID,
			CategoryName: categoryNames[article.CategoryID],
			Summary:      buildArticleSummary(article.Content, 60),
			CreatedAt:    article.CreatedAt,
			ViewCount:    article.ViewCount,
			Tags:         tags,
		})
	}
	helper.Success(c, api.PinnedArticlesResp{List: list}, "获取置顶文章成功")
}

// loadPinnedArticleIDs 读取站点管理员在 user_pinned_article 中保存的置顶文章 ID 顺序。
func loadPinnedArticleIDs() []int64 {
	var adminRole model.Role
	if err := dao.Db.Select("id").
		Where("code = ? AND status = ?", model.AdminRoleCode, model.RoleStatusEnabled).
		First(&adminRole).Error; err != nil {
		return nil
	}

	var owner struct {
		UserID int64 `gorm:"column:user_id"`
	}
	if err := dao.Db.Table(model.TableNameUserRole).
		Select("user_id").
		Where("role_id = ?", adminRole.ID).
		Order("user_id ASC").
		Limit(1).
		Scan(&owner).Error; err != nil || owner.UserID == 0 {
		return nil
	}

	ids := make([]int64, 0)
	if err := dao.Db.Model(&model.UserPinnedArticle{}).
		Where("user_id = ?", owner.UserID).
		Order("sort ASC, article_id ASC").
		Pluck("article_id", &ids).Error; err != nil {
		return nil
	}
	return ids
}

// buildArticleSummary 合并正文中的换行和连续空白，并按字符数截断生成摘要。
func buildArticleSummary(content string, maxRunes int) string {
	text := strings.Join(strings.Fields(content), " ")
	if utf8.RuneCountInString(text) <= maxRunes {
		return text
	}
	return string([]rune(text)[:maxRunes]) + "…"
}
