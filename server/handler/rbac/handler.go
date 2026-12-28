// Package rbac 实现 RBAC v2 的后台管理接口：用户角色分配、自定义角色与权限配置。
package rbac

// handler 是处理器接收者类型。空结构体不占内存，只用来给一组方法挂命名空间，
// 这样调用时写成 rbac.Handler.ListRoles(c)；同一接收者内方法名不能重复。
type handler struct{}

// Handler 是 RBAC 管理接口的处理器集合，零值即可使用，不需要 init() 初始化。
var Handler = handler{}
