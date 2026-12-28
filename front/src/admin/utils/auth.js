const TOKEN_KEY = "token";
const USER_KEY = "user";

export function getToken() {
  return localStorage.getItem(TOKEN_KEY);
}

export function getUser() {
  try {
    return JSON.parse(localStorage.getItem(USER_KEY) || "null");
  } catch {
    return null;
  }
}

export function setAuth({
  token,
  id,
  nickname,
  email,
  role,
  is_admin,
  permissions,
  has_admin_access,
}) {
  localStorage.setItem(TOKEN_KEY, token);
  const user = { nickname, role };
  if (id !== undefined) {
    user.id = id;
  }
  if (email !== undefined) {
    user.email = email;
  }
  if (is_admin !== undefined) {
    user.is_admin = Boolean(is_admin);
  }
  if (permissions !== undefined) {
    user.permissions = Array.isArray(permissions) ? permissions : [];
  }
  if (has_admin_access !== undefined) {
    user.has_admin_access = Boolean(has_admin_access);
  }
  localStorage.setItem(USER_KEY, JSON.stringify(user));
}

export function clearAuth() {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(USER_KEY);
}

// 是否有后台访问权限：兼容旧本地缓存里只有 role 字段的情况。
export function hasAdminAccess(user) {
  if (!user) {
    return false;
  }
  if (user.has_admin_access === true || user.is_admin === true) {
    return true;
  }
  if (Array.isArray(user.permissions) && user.permissions.length > 0) {
    return true;
  }
  return Number(user.role) === 1;
}
