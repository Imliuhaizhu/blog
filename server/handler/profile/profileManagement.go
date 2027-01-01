package profile

import (
	api "blog/api/profile"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	"blog/dao/rbac"
	siteconfig "blog/handler/config"
	"blog/helper"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GetProfile 获取当前登录管理员的个人信息。
// 请求示例：GET /admin/profile（需要管理员 Authorization: Bearer <token>）
func (adminHandler) GetProfile(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, http.StatusUnauthorized, "请先登录")
		return
	}

	var user model.User
	if err := dao.Db.Select("id, nickname, email, avatar, signature, address, education, work_experience, "+
		"social_accounts, tech_fields, hobbies").First(&user, info.UID).Error; err != nil {
		helper.Error(c, 1, "用户不存在")
		return
	}
	email, err := helper.DecryptEmail(user.Email)
	if err != nil {
		helper.Error(c, 1, "获取个人信息失败")
		return
	}
	user.Email = email
	helper.Success(c, buildProfileResp(user), "获取个人信息成功")
}

// GetMyArticles 查询当前登录管理员名下的文章，供“个人置顶”选择使用。
// 请求示例：GET /admin/profile/articles（需要管理员 Authorization: Bearer <token>）
func (adminHandler) GetMyArticles(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, http.StatusUnauthorized, "请先登录")
		return
	}

	var rows []struct {
		ID         int64
		Title      string
		CreatedAt  time.Time
		ViewCount  int32
		CategoryID int64
	}
	if err := dao.Db.Table(model.TableNameArticle).
		Select("id, title, created_at, view_count, category_id").
		Where("user_id = ? AND status = ?", info.UID, model.ArticleStatusPublished).
		Order("id desc").
		Limit(200).
		Scan(&rows).Error; err != nil {
		helper.Error(c, 1, "获取我的文章失败")
		return
	}
	articleIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		articleIDs = append(articleIDs, row.ID)
	}
	tagIDsByArticle, err := loadArticleTagIDs(articleIDs)
	if err != nil {
		helper.Error(c, 1, "获取我的文章失败")
		return
	}
	list := make([]api.MyArticleItem, 0, len(rows))
	for _, row := range rows {
		tagIDs := tagIDsByArticle[row.ID]
		if tagIDs == nil {
			tagIDs = make([]int64, 0)
		}
		list = append(list, api.MyArticleItem{
			ID:         row.ID,
			Title:      row.Title,
			CreatedAt:  row.CreatedAt,
			ViewCount:  row.ViewCount,
			CategoryID: row.CategoryID,
			TagIDs:     tagIDs,
		})
	}
	helper.Success(c, api.GetMyArticlesResp{List: list}, "获取我的文章成功")
}

// loadArticleTagIDs 从 article_tag 关联表批量查询文章标签 ID，按标签 ID 升序分组。
func loadArticleTagIDs(articleIDs []int64) (map[int64][]int64, error) {
	result := make(map[int64][]int64, len(articleIDs))
	if len(articleIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		ArticleID int64
		TagID     int64
	}
	if err := dao.Db.Model(&model.ArticleTag{}).
		Select("article_id, tag_id").
		Where("article_id IN ?", articleIDs).
		Order("article_id ASC, tag_id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ArticleID] = append(result[row.ArticleID], row.TagID)
	}
	return result, nil
}

// UpdateProfile 保存当前登录管理员的个人信息。
// 请求示例：PUT /admin/profile（JSON body）
func (adminHandler) UpdateProfile(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, http.StatusUnauthorized, "请先登录")
		return
	}

	var req api.UpdateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "参数格式不正确")
		return
	}

	// 文本字段做长度校验，避免超出数据库列宽或前端渲染过长。
	if utf8.RuneCountInString(req.Signature) > 120 {
		helper.Error(c, 1, "个性签名不能超过 120 个字")
		return
	}
	if utf8.RuneCountInString(req.Address) > 100 {
		helper.Error(c, 1, "现居地址不能超过 100 个字")
		return
	}
	if utf8.RuneCountInString(req.Education) > 3000 {
		helper.Error(c, 1, "求学经历不能超过 3000 个字")
		return
	}
	if utf8.RuneCountInString(req.WorkExperience) > 5000 {
		helper.Error(c, 1, "工作经历不能超过 5000 个字")
		return
	}

	var user model.User
	if err := dao.Db.Select("id, nickname, email, avatar").First(&user, info.UID).Error; err != nil {
		helper.Error(c, 1, "用户不存在")
		return
	}

	// 昵称允许修改；不传该字段时保持原值。
	newNickname := user.Nickname
	if req.Nickname != nil {
		n := strings.TrimSpace(*req.Nickname)
		if n == "" {
			helper.Error(c, 1, "昵称不能为空")
			return
		}
		if utf8.RuneCountInString(n) > maxUserNicknameLength {
			helper.Error(c, 1, "昵称不能超过 30 个字")
			return
		}
		newNickname = n
	}

	// 置顶文章只允许选自己名下的文章，最多 10 篇，顺序按前端提交的顺序保存。
	pinnedIDs, err := filterOwnArticleIDs(user.ID, req.PinnedArticleIDs)
	if err != nil {
		helper.Error(c, 1, "保存置顶文章失败，请稍后重试")
		return
	}

	now := time.Now()
	signature := strings.TrimSpace(req.Signature)
	address := strings.TrimSpace(req.Address)
	education := strings.TrimSpace(req.Education)
	workExperience := strings.TrimSpace(req.WorkExperience)
	socialAccounts := encodeJSON(cleanSocialAccounts(req.SocialAccounts))
	techFields := encodeJSON(cleanStringList(req.TechFields, 20, 30))
	hobbies := encodeJSON(cleanStringList(req.Hobbies, 20, 30))

	updates := map[string]any{
		"nickname":        newNickname,
		"signature":       signature,
		"address":         address,
		"education":       education,
		"work_experience": workExperience,
		"social_accounts": socialAccounts,
		"tech_fields":     techFields,
		"hobbies":         hobbies,
		"updated_at":      now,
	}
	// 资料字段在 user 表，置顶文章在 user_pinned_article 表，同一事务内更新，保证要么全部成功、要么全部失败。
	err = dao.Db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&model.UserPinnedArticle{}).Error; err != nil {
			return err
		}
		if len(pinnedIDs) == 0 {
			return nil
		}
		rows := make([]model.UserPinnedArticle, 0, len(pinnedIDs))
		for i, articleID := range pinnedIDs {
			rows = append(rows, model.UserPinnedArticle{UserID: user.ID, ArticleID: articleID, Sort: int32(i + 1)})
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		helper.Error(c, 1, "保存失败，请稍后重试")
		return
	}
	user.Nickname = newNickname
	user.Signature = signature
	user.Address = address
	user.Education = education
	user.WorkExperience = workExperience
	user.SocialAccounts = socialAccounts
	user.TechFields = techFields
	user.Hobbies = hobbies
	email, err := helper.DecryptEmail(user.Email)
	if err != nil {
		helper.Error(c, 1, "保存失败，请稍后重试")
		return
	}
	user.Email = email
	helper.Success(c, buildProfileResp(user), "个人信息已更新")
}

// UploadAvatar 上传当前登录管理员的头像，保存到 uploads/avatars 并更新资料里的头像地址。
// 请求示例：POST /admin/profile/avatar（multipart/form-data，字段名 avatar）
func (adminHandler) UploadAvatar(c *gin.Context) {
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, http.StatusUnauthorized, "请先登录")
		return
	}

	fileHeader, err := c.FormFile("avatar")
	if err != nil {
		helper.Error(c, 1, "请选择要上传的头像图片")
		return
	}
	uploadCfg := siteconfig.LoadUploadSettings()
	if int64(fileHeader.Size) > uploadCfg.AvatarMaxBytes() {
		helper.Error(c, 1, fmt.Sprintf("头像大小不能超过 %dMB", uploadCfg.AvatarMaxSizeMB))
		return
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if !uploadCfg.ExtensionAllowed(ext) {
		helper.Error(c, 1, fmt.Sprintf("仅支持 %s 格式的图片", uploadCfg.ExtensionsText()))
		return
	}

	// 读取文件头判断真实类型，防止把非图片文件改后缀上传。
	file, err := fileHeader.Open()
	if err != nil {
		helper.Error(c, 1, "读取图片失败")
		return
	}
	head := make([]byte, 512)
	n, _ := file.Read(head)
	_ = file.Close()
	if !strings.HasPrefix(helper.DetectImageType(head[:n]), "image/") {
		helper.Error(c, 1, "文件不是有效的图片")
		return
	}

	dir := filepath.Join("uploads", "avatars")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		helper.Error(c, 1, "创建头像目录失败")
		return
	}
	dst := filepath.Join(dir, randomFileName(ext))
	if err := c.SaveUploadedFile(fileHeader, dst); err != nil {
		helper.Error(c, 1, "保存头像失败，请稍后重试")
		return
	}

	url := "/uploads/avatars/" + filepath.Base(dst)
	var user model.User
	if err := dao.Db.Select("id, avatar").First(&user, info.UID).Error; err != nil {
		helper.RemoveUploadFile(url)
		helper.Error(c, 1, "获取个人信息失败")
		return
	}
	oldAvatar := user.Avatar
	if err := dao.Db.Model(&model.User{}).Where("id = ?", info.UID).
		UpdateColumns(map[string]any{"avatar": url, "updated_at": time.Now()}).Error; err != nil {
		helper.RemoveUploadFile(url)
		helper.Error(c, 1, "保存头像失败，请稍后重试")
		return
	}
	if oldAvatar != "" && oldAvatar != url {
		helper.RemoveUploadFile(oldAvatar)
	}
	helper.Success(c, api.AdminUploadAvatarResp{Avatar: url}, "头像上传成功")
}

func buildProfileResp(user model.User) api.AdminProfileResp {
	return api.AdminProfileResp{
		UserID:         user.ID,
		Nickname:       user.Nickname,
		Identities:     rbac.LoadDisplayIdentity(user.ID),
		Email:          user.Email,
		Avatar:         user.Avatar,
		Signature:      user.Signature,
		Address:        user.Address,
		Education:      user.Education,
		WorkExperience: user.WorkExperience,
		SocialAccounts: decodeSocialAccounts(user.SocialAccounts),
		TechFields:     decodeStringList(user.TechFields),
		Hobbies:        decodeStringList(user.Hobbies),
		PinnedArticles: loadPinnedArticles(user.ID),
	}
}

// filterOwnArticleIDs 去重、截断到 10 篇，并只保留归属当前用户的文章。
func filterOwnArticleIDs(userID int64, ids []int64) ([]int64, error) {
	ordered := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, id)
		if len(ordered) == 10 {
			break
		}
	}
	if len(ordered) == 0 {
		return ordered, nil
	}

	var ownIDs []int64
	if err := dao.Db.Table(model.TableNameArticle).
		Where("user_id = ? AND id IN ? AND status = ?", userID, ordered, model.ArticleStatusPublished).
		Pluck("id", &ownIDs).Error; err != nil {
		return nil, err
	}
	allowed := make(map[int64]struct{}, len(ownIDs))
	for _, id := range ownIDs {
		allowed[id] = struct{}{}
	}

	result := make([]int64, 0, len(ordered))
	for _, id := range ordered {
		if _, ok := allowed[id]; ok {
			result = append(result, id)
		}
	}
	return result, nil
}

// loadPinnedArticles 按置顶顺序补全文章标题等信息；只返回仍存在的已发布文章。
func loadPinnedArticles(userID int64) []api.PinnedArticle {
	result := make([]api.PinnedArticle, 0)
	var rows []struct {
		ID        int64     `gorm:"column:id"`
		Title     string    `gorm:"column:title"`
		CreatedAt time.Time `gorm:"column:created_at"`
		ViewCount int32     `gorm:"column:view_count"`
	}
	if err := dao.Db.Table(model.TableNameUserPinnedArticle+" AS upa").
		Select("a.id, a.title, a.created_at, a.view_count").
		Joins("JOIN article AS a ON a.id = upa.article_id").
		Where("upa.user_id = ? AND a.status = ?", userID, model.ArticleStatusPublished).
		Order("upa.sort ASC, upa.article_id ASC").
		Scan(&rows).Error; err != nil {
		return result
	}
	for _, row := range rows {
		result = append(result, api.PinnedArticle{
			ID:        row.ID,
			Title:     row.Title,
			CreatedAt: row.CreatedAt,
			ViewCount: row.ViewCount,
		})
	}
	return result
}

func encodeJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func decodeStringList(raw string) []string {
	list := make([]string, 0)
	if raw == "" {
		return list
	}
	_ = json.Unmarshal([]byte(raw), &list)
	if list == nil {
		list = make([]string, 0)
	}
	return list
}

func decodeSocialAccounts(raw string) []api.SocialAccount {
	list := make([]api.SocialAccount, 0)
	if raw == "" {
		return list
	}
	_ = json.Unmarshal([]byte(raw), &list)
	if list == nil {
		list = make([]api.SocialAccount, 0)
	}
	return list
}

// cleanStringList 去掉空白项和重复项，并限制条数与单项长度。
func cleanStringList(items []string, maxItems, maxLen int) []string {
	result := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if utf8.RuneCountInString(item) > maxLen {
			item = string([]rune(item)[:maxLen])
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
		if len(result) == maxItems {
			break
		}
	}
	return result
}

func cleanSocialAccounts(items []api.SocialAccount) []api.SocialAccount {
	result := make([]api.SocialAccount, 0)
	for _, item := range items {
		url := strings.TrimSpace(item.URL)
		if url == "" {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = "主页"
		}
		if utf8.RuneCountInString(name) > 30 {
			name = string([]rune(name)[:30])
		}
		if utf8.RuneCountInString(url) > 255 {
			url = string([]rune(url)[:255])
		}
		result = append(result, api.SocialAccount{Name: name, URL: url})
		if len(result) == 10 {
			break
		}
	}
	return result
}

func randomFileName(ext string) string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("avatar_%d%s", time.Now().UnixNano(), ext)
	}
	return hex.EncodeToString(buf) + ext
}
