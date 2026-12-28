import { request } from "./request";

// 权限节点管理：包含停用节点的完整权限树。
export function fetchPermissionList() {
  return request("/admin/permission/list");
}

// 新建权限节点（目录 / 菜单 / 操作）。
export function createPermission(payload) {
  return request("/admin/permission/create", { method: "POST", body: payload });
}

// 编辑权限节点。
export function updatePermission(payload) {
  return request("/admin/permission/update", { method: "PUT", body: payload });
}

// 删除权限节点。
export function deletePermission(id) {
  return request(`/admin/permission/${id}`, { method: "DELETE" });
}
