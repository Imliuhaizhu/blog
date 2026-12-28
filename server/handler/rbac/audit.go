package rbac

import (
	"blog/dao"
	"blog/dao/auth"
	"blog/dao/model"
	"encoding/json"
	"log"

	"github.com/gin-gonic/gin"
)

// recordAudit 写入统一审计日志（module=admin），失败只记录日志不影响主流程。
// 参数说明：
//   - action：动作编码，如 role.create、role.update、user.assign_roles
//   - targetType / targetID：操作对象类型与 ID，如 ("role", 2)
//   - before / after：操作前、操作后的数据快照，可以是任意结构（any），会序列化后存入 detail JSON
func recordAudit(c *gin.Context, action, targetType string, targetID int64, before, after any) {
	// 从 Gin 上下文取当前操作人的 UID；取不到时记 0，不影响日志写入
	operatorID := int64(0)
	if info, ok := auth.Get(c); ok {
		operatorID = info.UID
	}
	detail := make(map[string]any)
	if before != nil {
		detail["before"] = before
	}
	if after != nil {
		detail["after"] = after
	}
	payload := "{}"
	if len(detail) > 0 {
		if buf, err := json.Marshal(detail); err == nil {
			payload = string(buf)
		}
	}
	entry := model.AuditLog{
		Module:     model.AuditModuleAdmin,
		ActorID:    operatorID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     payload,
		IP:         c.ClientIP(),
	}
	// 写库失败只打日志，不向调用方返回错误：审计失败不应该导致用户的正常操作失败
	if err := dao.Db.Create(&entry).Error; err != nil {
		log.Printf("写入后台审计日志失败 action=%s target=%s:%d: %v", action, targetType, targetID, err)
	}
}
