import { request } from "./request";

// 当前登录用户的权限码与可访问后台菜单。
export function fetchMyPermissions() {
  return request("/admin/me/permissions");
}

// 全量权限树（目录 → 菜单 → 操作），用于角色权限配置。
export function fetchPermissionTree() {
  return request("/admin/permission/tree");
}

// 角色列表。
export function fetchRoles() {
  return request("/admin/role/list");
}

// 新建自定义角色。
export function createRole(payload) {
  return request("/admin/role/create", { method: "POST", body: payload });
}

// 编辑自定义角色（名称、说明、状态）。
export function updateRole(payload) {
  return request("/admin/role/update", { method: "PUT", body: payload });
}

// 删除自定义角色。
export function deleteRole(id) {
  return request(`/admin/role/${id}`, { method: "DELETE" });
}

// 查询角色已授权的权限节点 ID 列表。
export function fetchRolePermissions(roleId) {
  return request(`/admin/role/permissions?role_id=${encodeURIComponent(roleId)}`);
}

// 覆盖式保存角色权限配置。
export function saveRolePermissions(payload) {
  return request("/admin/role/permissions", { method: "PUT", body: payload });
}

// 后台用户列表。
export function fetchAdminUsers({ keyword = "", roleId = 0, page = 1, pageSize = 20 } = {}) {
  const params = new URLSearchParams();
  const trimmed = keyword.trim();
  if (trimmed) {
    params.set("keyword", trimmed);
  }
  if (roleId > 0) {
    params.set("role_id", roleId);
  }
  params.set("page", String(page));
  params.set("page_size", String(pageSize));
  return request(`/admin/user/list?${params.toString()}`);
}

// 覆盖式分配用户角色。
export function assignUserRoles(payload) {
  return request("/admin/user/roles", { method: "PUT", body: payload });
}

// 设置用户展示身份列表（角色身份或自定义头衔，最多 3 个），identities 传空数组表示恢复默认角色身份。
export function updateUserIdentity(payload) {
  return request("/admin/user/identity", { method: "PUT", body: payload });
}
