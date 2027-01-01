package rbac

import (
	api "blog/api/rbac"
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/authstate"
	"blog/dao/model"
	"blog/dao/rbac"
	"blog/helper"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 用户列表分页大小：默认 20 条，最大 50 条（防止一次拉太多）
const (
	defaultUserPageSize  = 20
	maxUserPageSize      = 50
	maxUserIdentityRunes = 20
)

// ListUsers 分页查询后台用户列表，带出角色、封禁状态与脱敏邮箱。
// 请求示例：GET /admin/user/list?keyword=小&role_id=2&page=1&page_size=20
func (handler) ListUsers(c *gin.Context) {
	// 1. 绑定 query 参数并处理分页默认值/上限
	var req api.AdminUserListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.Error(c, 1, "查询参数格式不正确")
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = defaultUserPageSize
	}
	if req.PageSize > maxUserPageSize {
		req.PageSize = maxUserPageSize
	}
	keyword := strings.TrimSpace(req.Keyword)

	// 2. 构造一个"可复用的查询"闭包：count 和查列表需要同一套筛选条件，
	//    所以用函数每次返回一个新的 *gorm.DB，避免条件互相污染
	build := func() *gorm.DB {
		q := dao.Db.Table(model.TableNameUser + " AS u").
			Joins("LEFT JOIN user_auth_state AS ua ON ua.user_id = u.id")
		// 按角色筛选：user_role 关联表存在对应绑定即命中
		if req.RoleID > 0 {
			q = q.Where("EXISTS (SELECT 1 FROM user_role ur WHERE ur.user_id = u.id AND ur.role_id = ?)", req.RoleID)
		}
		// 按 ID、昵称或邮箱哈希模糊搜索
		if keyword != "" {
			like := "%" + escapeLikeKeyword(keyword) + "%"
			emailHash := helper.HashEmail(keyword)
			if idValue, err := strconv.ParseInt(keyword, 10, 64); err == nil && idValue > 0 {
				q = q.Where("(u.id = ? OR u.nickname LIKE ? OR u.email_hash = ?)", idValue, like, emailHash)
			} else {
				q = q.Where("(u.nickname LIKE ? OR u.email_hash = ?)", like, emailHash)
			}
		}
		return q
	}

	// 3. 先查总条数（分页用）
	var total int64
	if err := build().Count(&total).Error; err != nil {
		helper.Error(c, 1, "获取用户列表失败")
		return
	}

	// 4. 查当前页的用户数据：按 ID 倒序（新用户在前），OFFSET + LIMIT 分页
	var rows []struct {
		ID            int64
		Nickname      string
		Email         string
		CreatedAt     time.Time
		BannedForever bool
		BannedUntil   *time.Time
		MutedUntil    *time.Time
	}
	if err := build().
		Select("u.id, u.nickname, u.email, u.created_at, COALESCE(ua.banned_forever, 0) AS banned_forever, ua.banned_until, u.muted_until").
		Order("u.id DESC").
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		Scan(&rows).Error; err != nil {
		helper.Error(c, 1, "获取用户列表失败")
		return
	}

	// 5. 批量查这批用户的角色，避免逐用户查询（N+1 问题）
	userIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		userIDs = append(userIDs, row.ID)
	}
	rolesByUser := loadUserRoles(userIDs)
	identities := rbac.LoadDisplayIdentities(userIDs)

	// 6. 组装列表项
	now := time.Now()
	list := make([]api.AdminUserItem, 0, len(rows))
	for _, row := range rows {
		roles := rolesByUser[row.ID]
		if roles == nil {
			roles = []api.UserRoleItem{} // 没角色也要给空数组，保证 JSON 是 []
		}
		// 判断是否超级管理员：拥有启用中的内置 admin 角色
		isAdmin := false
		for _, r := range roles {
			if r.Code == model.AdminRoleCode && r.Status == model.RoleStatusEnabled {
				isAdmin = true
			}
		}
		// 封禁状态：永久封禁，或封禁截止时间还没到，都算 banned
		status := "normal"
		if row.BannedForever || (row.BannedUntil != nil && now.Before(*row.BannedUntil)) {
			status = "banned"
		}
		// 邮箱在库里是密文，先解密再打码（如 ab***@qq.com），既不泄露完整邮箱又能让管理员辨认
		email := ""
		if plain, err := helper.DecryptEmail(row.Email); err == nil {
			email = helper.MaskEmail(plain)
		}
		display := identities[row.ID]
		list = append(list, api.AdminUserItem{
			ID:                 row.ID,
			Nickname:           row.Nickname,
			Email:              email,
			Roles:              roles,
			IsAdmin:            isAdmin,
			Identities:         display.Final,
			DefaultIdentities:  display.DefaultNames(),
			SelectedIdentities: identityItemsOf(display.Selected),
			Status:             status,
			BannedUntil:        row.BannedUntil,
			MutedUntil:         row.MutedUntil,
			CreatedAt:          row.CreatedAt,
		})
	}

	helper.Success(c, api.AdminUserListResp{List: list, Total: total}, "获取用户列表成功")
}

// loadUserRoles 批量查询一批用户各自绑定的角色（含停用角色，以便后台展示），按角色排序值返回。
func loadUserRoles(userIDs []int64) map[int64][]api.UserRoleItem {
	result := make(map[int64][]api.UserRoleItem, len(userIDs))
	if len(userIDs) == 0 {
		return result
	}
	var assignments []struct {
		UserID int64
		RoleID int64
	}
	if err := dao.Db.Model(&model.UserRole{}).
		Select("user_id, role_id").
		Where("user_id IN ?", userIDs).
		Scan(&assignments).Error; err != nil {
		log.Printf("查询用户角色关联失败: %v", err)
		return result
	}
	roleSetByUser := make(map[int64]map[int64]struct{}, len(userIDs))
	allRoleIDs := make([]int64, 0)
	roleSeen := make(map[int64]struct{})
	for _, row := range assignments {
		set := roleSetByUser[row.UserID]
		if set == nil {
			set = make(map[int64]struct{})
			roleSetByUser[row.UserID] = set
		}
		set[row.RoleID] = struct{}{}
		if _, ok := roleSeen[row.RoleID]; ok {
			continue
		}
		roleSeen[row.RoleID] = struct{}{}
		allRoleIDs = append(allRoleIDs, row.RoleID)
	}
	if len(allRoleIDs) == 0 {
		return result
	}
	var roles []model.Role
	if err := dao.Db.Select("id, code, name, status").
		Where("id IN ?", allRoleIDs).
		Order("sort ASC, id ASC").
		Find(&roles).Error; err != nil {
		log.Printf("查询角色失败: %v", err)
		return result
	}
	for _, userID := range userIDs {
		set := roleSetByUser[userID]
		if len(set) == 0 {
			continue
		}
		for _, role := range roles {
			if _, ok := set[role.ID]; !ok {
				continue
			}
			result[userID] = append(result[userID], api.UserRoleItem{
				ID:     role.ID,
				Code:   role.Code,
				Name:   role.Name,
				Status: role.Status,
			})
		}
	}
	return result
}

// AssignUserRoles 覆盖式保存用户的角色列表，保存后递增 token_version 并刷新权限缓存。
// 请求示例：PUT /admin/user/roles {"user_id":1000000002,"role_ids":[2,3]}
func (handler) AssignUserRoles(c *gin.Context) {
	// 1. 取操作人身份（后面要做权限校验和"不能改自己"的判断）
	info, ok := auth.Get(c)
	if !ok {
		helper.Error(c, 401, "请先登录")
		return
	}
	// 2. 绑定参数
	var req api.AssignUserRolesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "用户 ID 不能为空")
		return
	}
	// 3. 不允许修改自己的角色，防止管理员把自己降权/锁死
	if req.UserID == info.UID {
		helper.Error(c, 1, "不能修改自己的角色")
		return
	}

	// 4. 确认目标用户存在
	var target model.User
	if err := dao.Db.Select("id, nickname").First(&target, req.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "用户不存在")
			return
		}
		helper.Error(c, 1, "分配角色失败，请稍后重试")
		return
	}

	// 5. 对传入的角色 ID 去重、过滤非正数，并校验这些角色都存在且处于启用状态
	roleIDs := uniqueInt64(req.RoleIDs)
	var roles []model.Role
	if len(roleIDs) > 0 {
		if err := dao.Db.Where("id IN ?", roleIDs).Find(&roles).Error; err != nil {
			helper.Error(c, 1, "分配角色失败，请稍后重试")
			return
		}
		// 查出来的数量比传入少，说明有不存在的角色
		if len(roles) != len(roleIDs) {
			helper.Error(c, 1, "包含不存在的角色")
			return
		}
		// 停用的角色不能被分配
		for _, role := range roles {
			if role.Status != model.RoleStatusEnabled {
				helper.Error(c, 1, "角色「"+role.Name+"」已停用，不能分配")
				return
			}
		}
	}

	// 6. 权限边界校验：
	//    - 普通管理员不能分配超级管理员角色
	//    - 普通管理员也不能调整原本就是超级管理员的用户
	//    - 任何操作都不能把最后一个超级管理员降级
	wasAdmin := userHasActiveAdminRole(req.UserID)
	if !info.IsAdmin {
		for _, role := range roles {
			if role.Code == model.AdminRoleCode {
				helper.Error(c, 1, "只有超级管理员可以分配超级管理员角色")
				return
			}
		}
		if wasAdmin {
			helper.Error(c, 1, "只有超级管理员可以调整超级管理员的角色")
			return
		}
	}
	willBeAdmin := false
	newCodes := make([]string, 0, len(roles))
	for _, role := range roles {
		newCodes = append(newCodes, role.Code)
		if role.Code == model.AdminRoleCode {
			willBeAdmin = true
		}
	}
	// 如果目标原来是管理员、这次不再是，检查系统里还有没有别的启用管理员
	if wasAdmin && !willBeAdmin {
		var adminRole model.Role
		err := dao.Db.Select("id").
			Where("code = ? AND status = ?", model.AdminRoleCode, model.RoleStatusEnabled).
			First(&adminRole).Error
		if err != nil {
			helper.Error(c, 1, "分配角色失败，请稍后重试")
			return
		}
		var adminCount int64
		if err := dao.Db.Model(&model.UserRole{}).
			Where("role_id = ?", adminRole.ID).
			Count(&adminCount).Error; err != nil {
			helper.Error(c, 1, "分配角色失败，请稍后重试")
			return
		}
		if adminCount <= 1 {
			helper.Error(c, 1, "至少保留一个超级管理员")
			return
		}
	}

	// 7. 记录修改前的角色编码（审计日志 before 快照）
	beforeCodes := loadUserRoleCodes(req.UserID)
	// 8. 覆盖式保存：事务内先清空旧关联，再批量写入 user_role
	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", req.UserID).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		if len(roleIDs) > 0 {
			rows := make([]model.UserRole, 0, len(roleIDs))
			for _, roleID := range roleIDs {
				rows = append(rows, model.UserRole{UserID: req.UserID, RoleID: roleID})
			}
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("分配用户角色失败 user_id=%d: %v", req.UserID, err)
		helper.Error(c, 1, "分配角色失败，请稍后重试")
		return
	}

	// 9. 权限变化后的收尾：
	//    9.1 清掉该用户 30 秒的身份缓存，让新权限立即生效
	rbac.InvalidateUser(req.UserID)
	//    9.2 递增 token_version，让该用户手里的旧 JWT 立即失效（强制重新登录）
	if err := authstate.IncrementTokenVersion(req.UserID); err != nil {
		// 失败只记录，不阻断流程（缓存已清，本次仍返回成功）
		log.Printf("分配角色后递增 token_version 失败 user_id=%d: %v", req.UserID, err)
	}
	//    9.3 写审计日志
	recordAudit(c, "user.assign_roles", "user", req.UserID,
		map[string]any{"role_codes": beforeCodes},
		map[string]any{"role_codes": newCodes})
	helper.Success(c, api.AssignUserRolesResp{}, "分配角色成功")
}

// UpdateUserIdentity 修改用户对外展示的身份列表（角色身份或自定义头衔，最多 3 个）；
// identities 传空数组表示清除显式选择、恢复默认角色身份。
// 请求示例：PUT /admin/user/identity {"user_id":1000000002,"identities":[{"role_id":12},{"role_id":0,"name":"内容主编"}]}
func (handler) UpdateUserIdentity(c *gin.Context) {
	var req api.UpdateUserIdentityReq
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, 1, "用户 ID 不能为空")
		return
	}

	var target model.User
	if err := dao.Db.Select("id").First(&target, req.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			helper.Error(c, 1, "用户不存在")
			return
		}
		helper.Error(c, 1, "修改身份标识失败，请稍后重试")
		return
	}

	before := rbac.LoadDisplayIdentities([]int64{req.UserID})[req.UserID]
	items, msg := buildIdentitySelections(req.Identities, roleNameMap(before), nil, true)
	if msg != "" {
		helper.Error(c, 1, msg)
		return
	}

	err := dao.Db.Transaction(func(tx *gorm.DB) error {
		return saveDisplayIdentities(tx, req.UserID, items)
	})
	if err != nil {
		log.Printf("保存用户身份标识失败 user_id=%d: %v", req.UserID, err)
		helper.Error(c, 1, "修改身份标识失败，请稍后重试")
		return
	}

	after := rbac.LoadDisplayIdentity(req.UserID)
	recordAudit(c, "user.update_identity", "user", req.UserID,
		map[string]any{"identities": before.Final},
		map[string]any{"identities": after})
	helper.Success(c, api.UpdateUserIdentityResp{UserID: req.UserID, Identities: after}, "身份标识已更新")
}

// validateUserIdentity 清洗并校验自定义身份标识；空值合法，表示恢复默认角色身份。
func validateUserIdentity(raw string) (string, string) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", ""
	}
	if utf8.RuneCountInString(value) > maxUserIdentityRunes {
		return "", "身份标识不能超过 20 个字"
	}
	for _, r := range value {
		if !unicode.IsPrint(r) {
			return "", "身份标识包含非法字符"
		}
	}
	return value, ""
}

// escapeLikeKeyword 转义 LIKE 查询中的通配符，避免用户输入被当成模式匹配。
func escapeLikeKeyword(value string) string {
	return strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(value)
}

// uniqueInt64 对 ID 切片去重并过滤掉 <= 0 的值，保持原有顺序。
func uniqueInt64(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids)) // 已出现过的 ID 集合
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

// userHasActiveAdminRole 判断用户是否拥有启用中的超级管理员角色；查询失败按非管理员处理。
func userHasActiveAdminRole(userID int64) bool {
	var count int64
	if err := dao.Db.Table(model.TableNameUserRole+" AS ur").
		Joins("JOIN `role` AS r ON r.id = ur.role_id").
		Where("ur.user_id = ? AND r.code = ? AND r.status = ?", userID, model.AdminRoleCode, model.RoleStatusEnabled).
		Count(&count).Error; err != nil {
		log.Printf("查询用户管理员角色失败 user_id=%d: %v", userID, err)
		return false
	}
	return count > 0
}

// loadUserRoleCodes 查询用户当前绑定的所有角色编码（含停用角色），用于审计日志记录。
func loadUserRoleCodes(userID int64) []string {
	codes := make([]string, 0)
	if err := dao.Db.Table(model.TableNameUserRole+" AS ur").
		Joins("JOIN `role` AS r ON r.id = ur.role_id").
		Where("ur.user_id = ?", userID).
		Order("r.sort ASC, r.id ASC").
		Pluck("r.code", &codes).Error; err != nil {
		log.Printf("查询用户角色编码失败 user_id=%d: %v", userID, err)
		return []string{}
	}
	return codes
}
