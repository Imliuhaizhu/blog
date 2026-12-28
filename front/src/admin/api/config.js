import { request } from "./request";

export function fetchAdminConfigs({
  page = 1,
  pageSize = 10,
  keyword = "",
  groupName = "",
} = {}) {
  const params = new URLSearchParams({ page, page_size: pageSize });
  const trimmed = keyword.trim();
  if (trimmed) {
    params.set("keyword", trimmed);
  }
  if (groupName) {
    params.set("group_name", groupName);
  }
  return request(`/admin/config/list?${params.toString()}`);
}

export function fetchAdminConfigStats() {
  return request("/admin/config/stats");
}

export function createAdminConfig(payload) {
  return request("/admin/config", { method: "POST", body: payload });
}

export function updateAdminConfig(id, payload) {
  return request(`/admin/config/${id}`, { method: "PUT", body: payload });
}

export function deleteAdminConfig(id) {
  return request(`/admin/config/${id}`, { method: "DELETE" });
}
