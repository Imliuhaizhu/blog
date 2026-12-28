<script setup>
import { computed, h, onMounted, ref, watch, watchEffect } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  NAvatar,
  NDropdown,
  NIcon,
  NLayout,
  NLayoutContent,
  NLayoutHeader,
  NLayoutSider,
  NMenu,
  useDialog,
} from "naive-ui";
import {
  ChatbubbleEllipsesOutline,
  ChatbubblesOutline,
  CloseOutline,
  DocumentTextOutline,
  FolderOpenOutline,
  KeyOutline,
  PeopleOutline,
  PersonCircleOutline,
  PricetagsOutline,
  SettingsOutline,
  ShieldCheckmarkOutline,
} from "@vicons/ionicons5";
import { clearAuth, getUser } from "../utils/auth";
import { loadSiteConfig, siteConfig } from "../utils/siteConfig";
import { logout as requestLogout } from "../api/auth";
import { fetchMyPermissions } from "../api/rbac";
import { fetchProfile } from "../api/profile";
import { profileStore } from "../utils/profileStore";
import { isTabDirty, removeTab, tabsStore } from "../utils/tabsStore";

const FRONT_URL = (import.meta.env.VITE_FRONT_URL || "").replace(/\/+$/, "");

function renderIcon(icon) {
  return () => h(NIcon, null, { default: () => h(icon) });
}

const ALL_MENU_OPTIONS = [
  { label: "文章管理", key: "articles", icon: renderIcon(DocumentTextOutline), permission: "menu:article" },
  {
    label: "评论管理",
    key: "comments",
    icon: renderIcon(ChatbubbleEllipsesOutline),
    permission: "menu:comment",
  },
  {
    label: "聊天室管理",
    key: "chat",
    icon: renderIcon(ChatbubblesOutline),
    permission: "menu:chat",
  },
  { label: "分类管理", key: "categories", icon: renderIcon(FolderOpenOutline), permission: "menu:category" },
  { label: "标签管理", key: "tags", icon: renderIcon(PricetagsOutline), permission: "menu:tag" },
  { label: "用户管理", key: "users", icon: renderIcon(PeopleOutline), permission: "menu:user" },
  { label: "角色权限", key: "roles", icon: renderIcon(ShieldCheckmarkOutline), permission: "menu:role" },
  { label: "权限节点", key: "permissions", icon: renderIcon(KeyOutline), permission: "menu:permission" },
  { label: "配置管理", key: "configs", icon: renderIcon(SettingsOutline), permission: "menu:config" },
  { label: "个人资料", key: "profile", icon: renderIcon(PersonCircleOutline), permission: "profile:update" },
];

const allowedCodes = ref(null);
const isSuperAdmin = ref(false);
const menuOptions = computed(() => {
  if (!allowedCodes.value) {
    return ALL_MENU_OPTIONS;
  }
  if (isSuperAdmin.value) {
    return ALL_MENU_OPTIONS;
  }
  return ALL_MENU_OPTIONS.filter((item) => allowedCodes.value.has(item.permission));
});

async function loadPermissions() {
  try {
    const data = await fetchMyPermissions();
    isSuperAdmin.value = Boolean(data?.is_admin);
    const codes = new Set(data?.permissions || []);
    for (const menu of data?.menus || []) {
      if (menu?.code) {
        codes.add(menu.code);
      }
    }
    allowedCodes.value = codes;
  } catch {
    // 权限接口异常时不阻塞后台布局渲染，具体接口仍由后端校验权限。
    allowedCodes.value = null;
  }
}

function menuKeyForName(name) {
  if (typeof name !== "string") {
    return "";
  }
  if (name.startsWith("article")) {
    return "articles";
  }
  if (name.startsWith("profile")) {
    return "profile";
  }
  return name;
}

const visibleTabs = computed(() => {
  if (!allowedCodes.value || isSuperAdmin.value) {
    return tabsStore.tabs;
  }
  const allowedKeys = new Set(menuOptions.value.map((item) => item.key));
  return tabsStore.tabs.filter((tab) => allowedKeys.has(menuKeyForName(tab.name)));
});

const route = useRoute();
const router = useRouter();
const dialog = useDialog();
const user = getUser();
const displayNickname = computed(
  () => profileStore.nickname || user?.nickname || ""
);
const userInitial = computed(() =>
  (displayNickname.value || "A").slice(0, 1).toUpperCase()
);
const avatar = computed(() => profileStore.avatar);
const collapsed = ref(false);

async function loadAvatar() {
  try {
    const profile = await fetchProfile();
    profileStore.avatar = profile?.avatar || "";
    profileStore.nickname = profile?.nickname || "";
  } catch {
    // 获取失败时保留当前头像
  }
}

onMounted(() => {
  loadPermissions();
  loadAvatar();
  loadSiteConfig();
});
watch(() => route.fullPath, loadAvatar);

const activeKey = computed(() => {
  const name = typeof route.name === "string" ? route.name : "";
  if (name.startsWith("article")) {
    return "articles";
  }
  if (name.startsWith("profile")) {
    return "profile";
  }
  return name || "articles";
});

// 当前路由属于哪个菜单；自定义角色进后台时如果默认页没有权限，自动跳到第一个可访问菜单。
watch(
  [allowedCodes, () => route.name, isSuperAdmin],
  () => {
    if (!allowedCodes.value || isSuperAdmin.value) {
      return;
    }
    const options = menuOptions.value;
    if (options.length === 0) {
      return;
    }
    const current = activeKey.value;
    if (options.some((item) => item.key === current)) {
      return;
    }
    const first = options[0];
    if (first && route.name !== first.key) {
      router.replace({ name: first.key });
    }
  },
  { immediate: true }
);

function onMenuSelect(key) {
  router.push({ name: key });
}

function activateTab(tab) {
  if (tab.key !== route.fullPath) {
    router.push(tab.key);
  }
}

async function performCloseTab(tab) {
  const index = tabsStore.tabs.findIndex((item) => item.key === tab.key);
  if (index === -1) {
    return;
  }
  if (tab.key !== route.fullPath) {
    removeTab(tab.key);
    return;
  }
  const candidates = visibleTabs.value.filter((item) => item.key !== tab.key);
  const fallback = candidates[0];
  await router.push(fallback ? fallback.key : "/admin/articles");
  removeTab(tab.key);
}

function closeTab(tab) {
  if (!isTabDirty(tab.key)) {
    performCloseTab(tab);
    return;
  }
  dialog.warning({
    title: "未保存的更改",
    content: "当前页签有尚未保存的内容，关闭后修改将丢失，确定关闭吗？",
    positiveText: "仍然关闭",
    negativeText: "继续编辑",
    maskClosable: false,
    onPositiveClick: () => {
      performCloseTab(tab);
    },
  });
}

const userOptions = [
  { label: "查看前台", key: "front" },
  { type: "divider", key: "divider" },
  { label: "退出登录", key: "logout" },
];

async function onUserAction(key) {
  if (key === "front") {
    window.open(FRONT_URL || "/", "_blank", "noopener");
  } else if (key === "logout") {
    try {
      // 先让服务端递增 token_version 使当前令牌失效，失败（如已过期）也不阻塞本地退出。
      await requestLogout();
    } catch {
      // 忽略退出接口异常
    }
    clearAuth();
    window.location.href = FRONT_URL ? `${FRONT_URL}/` : "/";
  }
}

watchEffect(() => {
  document.title = `${route.meta.title || "后台管理"} - ${siteConfig.title} 后台`;
});
</script>

<template>
  <n-layout has-sider class="admin-shell">
    <n-layout-sider
      v-model:collapsed="collapsed"
      inverted
      bordered
      collapse-mode="width"
      :collapsed-width="64"
      :width="220"
      show-trigger
      :native-scrollbar="false"
    >
      <div v-if="!collapsed" class="sider-brand">{{ siteConfig.title }} · 后台</div>
      <n-menu
        inverted
        :value="activeKey"
        :options="menuOptions"
        :collapsed="collapsed"
        :collapsed-width="64"
        :collapsed-icon-size="20"
        @update:value="onMenuSelect"
      />
    </n-layout-sider>

    <n-layout>
      <n-layout-header bordered class="admin-header">
        <span class="admin-header-title">
          {{ route.meta.title || "后台管理" }}
        </span>
        <n-dropdown
          :options="userOptions"
          trigger="click"
          @select="onUserAction"
        >
          <div class="admin-header-user">
            <n-avatar v-if="avatar" round size="small" :src="avatar" />
            <n-avatar v-else round size="small">{{ userInitial }}</n-avatar>
            <span>{{ displayNickname }}</span>
          </div>
        </n-dropdown>
      </n-layout-header>

      <div class="admin-tabs">
        <div
          v-for="tab in visibleTabs"
          :key="tab.key"
          class="admin-tab"
          :class="{ active: tab.key === route.fullPath }"
          @click="activateTab(tab)"
        >
          <span>{{ tab.title }}</span>
          <span
            v-if="!tab.affix"
            class="admin-tab-close"
            title="关闭"
            @click.stop="closeTab(tab)"
          >
            <n-icon size="13"><CloseOutline /></n-icon>
          </span>
        </div>
      </div>

      <n-layout-content class="admin-content" :native-scrollbar="false">
        <component
          :is="tab.component"
          v-for="tab in visibleTabs"
          :key="`${tab.key}:${tab.version}`"
          v-show="tab.key === route.fullPath"
        />
      </n-layout-content>
    </n-layout>
  </n-layout>
</template>
