<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, provide, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  fetchCategories,
  fetchMyProfile,
  fetchSiteProfile,
  fetchTags,
} from "../api/article";
import { logoutChat } from "../api/chat";
import { loadSiteConfig, siteConfig } from "../utils/siteConfig";
import PixelBackdrop from "../components/PixelBackdrop.vue";
import PixelIcon from "../components/PixelIcon.vue";
import ThemeToggle from "../components/ThemeToggle.vue";
import "../assets/main.css";

const route = useRoute();
const router = useRouter();

function readUser() {
  try {
    return JSON.parse(localStorage.getItem("user") || "null");
  } catch {
    return null;
  }
}

const user = ref(readUser());
const myProfile = ref(null);
const headerNickname = computed(
  () => myProfile.value?.nickname || user.value?.nickname || ""
);
const userInitial = computed(() =>
  (headerNickname.value || "U").slice(0, 1).toUpperCase()
);
const adminUrl =
  (import.meta.env.VITE_ADMIN_URL || "/admin").replace(/\/+$/, "");

// 站点管理员的公开个人资料，首页个人卡片使用。
const account = reactive({ profile: null });
provide("account", account);

async function loadAccount() {
  try {
    account.profile = await fetchSiteProfile();
  } catch {
    account.profile = null;
  }
}

// 当前登录用户自己的资料，顶栏头像和昵称使用，避免误显示成站点管理员的头像。
async function loadMyProfile() {
  if (!localStorage.getItem("token")) {
    myProfile.value = null;
    return;
  }
  try {
    myProfile.value = await fetchMyProfile();
  } catch {
    myProfile.value = null;
  }
}

// 登录/退出/令牌失效后同步头部展示的用户信息与个人资料。
function syncAuthState() {
  const next = readUser();
  const changed = (next?.nickname || "") !== (user.value?.nickname || "");
  user.value = next;
  loadMyProfile();
  if (changed) {
    loadAccount();
  }
}

async function logout() {
  // 通知聊天室递增 token_version 使旧令牌失效（失败不阻塞本地退出）。
  await logoutChat();
  localStorage.removeItem("token");
  localStorage.removeItem("user");
  // 清理聊天室保存在本地的屏蔽名单，避免共用设备残留。
  localStorage.removeItem("chat_blocked_users");
  user.value = null;
  myProfile.value = null;
  account.profile = null;
  router.push("/");
}

// 分类、标签数据在顶栏下拉和首页个人卡片共用，这里加载一次后 provide 给子页面。
const site = reactive({ categories: [], tags: [] });
provide("site", site);

async function loadSiteData() {
  const [catResult, tagResult] = await Promise.allSettled([
    fetchCategories(),
    fetchTags(),
  ]);
  if (catResult.status === "fulfilled") {
    site.categories = catResult.value.List ?? [];
  }
  if (tagResult.status === "fulfilled") {
    site.tags = tagResult.value.List ?? [];
  }
}

const categoryTree = computed(() => {
  const nodes = new Map();
  const roots = [];
  for (const item of site.categories) {
    nodes.set(item.id, { ...item, children: [] });
  }
  for (const item of site.categories) {
    const node = nodes.get(item.id);
    const parent = nodes.get(item.parent_id);
    if (item.parent_id > 0 && parent) {
      parent.children.push(node);
    } else {
      roots.push(node);
    }
  }
  return roots;
});

// 把任意层级的分类树按深度展开成列表，下拉菜单按层级缩进展示。
const categoryMenuItems = computed(() => {
  const items = [];
  const walk = (nodes, depth) => {
    for (const node of nodes) {
      items.push({ id: node.id, name: node.name, depth });
      walk(node.children, depth + 1);
    }
  };
  walk(categoryTree.value, 0);
  return items;
});

const openMenu = ref("");
const mobileMenuOpen = ref(false);

function toggleMenu(name) {
  openMenu.value = openMenu.value === name ? "" : name;
}

function closeMenus() {
  openMenu.value = "";
}

function toggleMobileMenu() {
  closeMenus();
  mobileMenuOpen.value = !mobileMenuOpen.value;
}

function closeMobileMenu() {
  mobileMenuOpen.value = false;
}

function goCategory(categoryId) {
  closeMenus();
  closeMobileMenu();
  router.push({
    name: "home",
    query: categoryId > 0 ? { categoryId } : {},
  });
}

function goTag(tagId) {
  closeMenus();
  closeMobileMenu();
  router.push({ name: "home", query: { tagId } });
}

const keyword = ref("");

watch(
  () => route.query.keyword,
  (value) => {
    keyword.value = typeof value === "string" ? value : "";
  },
  { immediate: true }
);

function submitSearch() {
  closeMenus();
  closeMobileMenu();
  const value = keyword.value.trim();
  router.push({ name: "home", query: value ? { keyword: value } : {} });
}

function onDocumentClick(event) {
  if (!event.target.closest(".nav-dropdown")) {
    closeMenus();
  }
}

function onKeydown(event) {
  if (event.key === "Escape") {
    closeMenus();
    closeMobileMenu();
  }
}

function onResize() {
  if (window.innerWidth > 900) {
    closeMobileMenu();
  }
}

async function onMobileLogout() {
  closeMobileMenu();
  await logout();
}

watch(mobileMenuOpen, (open) => {
  document.body.style.overflow = open ? "hidden" : "";
});

watch(
  () => route.fullPath,
  () => {
    syncAuthState();
    closeMobileMenu();
  }
);

onMounted(() => {
  loadSiteConfig();
  loadSiteData();
  loadAccount();
  loadMyProfile();
  window.addEventListener("my-profile-updated", loadMyProfile);
  window.addEventListener("auth-changed", syncAuthState);
  window.addEventListener("resize", onResize);
  document.addEventListener("click", onDocumentClick);
  document.addEventListener("keydown", onKeydown);
});

onBeforeUnmount(() => {
  window.removeEventListener("my-profile-updated", loadMyProfile);
  window.removeEventListener("auth-changed", syncAuthState);
  window.removeEventListener("resize", onResize);
  document.removeEventListener("click", onDocumentClick);
  document.removeEventListener("keydown", onKeydown);
  document.body.style.overflow = "";
});
</script>

<template>
  <PixelBackdrop />
  <header class="site-header">
    <div class="container header-inner">
      <RouterLink class="brand" to="/">
        <span class="brand-mark"><PixelIcon name="cat" :size="22" /></span>
        <span class="brand-name">{{ siteConfig.title }}</span>
      </RouterLink>

      <form class="header-search" role="search" @submit.prevent="submitSearch">
        <button class="search-btn" type="submit" aria-label="搜索">
          <PixelIcon name="search" :size="16" />
        </button>
        <input
          v-model="keyword"
          type="search"
          placeholder="搜索文章…"
          aria-label="搜索文章"
        />
      </form>

      <nav class="header-nav">
        <RouterLink class="nav-link" to="/" aria-label="首页">
          <PixelIcon name="home" :size="16" />
          <span class="nav-text">首页</span>
        </RouterLink>

        <div class="nav-dropdown">
          <button
            class="nav-link nav-btn"
            type="button"
            :class="{ 'is-open': openMenu === 'category' }"
            @click="toggleMenu('category')"
          >
            <PixelIcon name="category" :size="16" />
            <span class="nav-text">分类</span>
            <svg class="caret-icon" viewBox="0 0 24 24" aria-hidden="true">
              <path d="m6 9 6 6 6-6" />
            </svg>
          </button>
          <div v-if="openMenu === 'category'" class="dropdown-panel dropdown-category">
            <button type="button" class="dropdown-item" @click="goCategory(0)">
              全部分类
            </button>
            <button
              v-for="item in categoryMenuItems"
              :key="item.id"
              type="button"
              class="dropdown-item"
              :class="{ 'is-root': item.depth === 0 }"
              :style="{ paddingLeft: `${10 + item.depth * 16}px` }"
              @click="goCategory(item.id)"
            >
              {{ item.name }}
            </button>
            <p v-if="site.categories.length === 0" class="dropdown-empty">暂无分类</p>
          </div>
        </div>

        <div class="nav-dropdown">
          <button
            class="nav-link nav-btn"
            type="button"
            :class="{ 'is-open': openMenu === 'tag' }"
            @click="toggleMenu('tag')"
          >
            <PixelIcon name="tag" :size="16" />
            <span class="nav-text">标签</span>
          </button>
          <div v-if="openMenu === 'tag'" class="dropdown-panel dropdown-tags">
            <button
              v-for="tag in site.tags"
              :key="tag.id"
              type="button"
              class="dropdown-tag"
              @click="goTag(tag.id)"
            >
              {{ tag.name }}
            </button>
            <p v-if="site.tags.length === 0" class="dropdown-empty">暂无标签</p>
          </div>
        </div>

        <RouterLink class="nav-link" to="/ranking" aria-label="排行榜">
          <PixelIcon name="ranking" :size="16" />
          <span class="nav-text">排行榜</span>
        </RouterLink>

        <RouterLink class="nav-link" to="/arena" aria-label="赛博斗蛐蛐">
          <PixelIcon name="arena" :size="16" />
          <span class="nav-text">赛博斗蛐蛐</span>
        </RouterLink>

        <RouterLink class="nav-link" to="/chat" aria-label="聊天室">
          <PixelIcon name="chat" :size="16" />
          <span class="nav-text">聊天室</span>
        </RouterLink>
      </nav>

      <div class="header-user">
        <ThemeToggle />
        <template v-if="user">
          <a
            v-if="user.has_admin_access || user.is_admin || user.role === 1"
            class="header-admin"
            :href="adminUrl"
            target="_blank"
            rel="noopener"
          >
            后台管理
          </a>
          <RouterLink
            class="header-user-link"
            :to="{ name: 'settings' }"
            aria-label="账号设置"
            title="账号设置"
          >
            <img
              v-if="myProfile?.avatar"
              class="user-avatar-img"
              :src="myProfile.avatar"
              alt="头像"
            />
            <span v-else class="user-avatar">{{ userInitial }}</span>
            <span class="header-nickname">{{ headerNickname }}</span>
          </RouterLink>
          <button class="header-logout" type="button" @click="logout">
            退出
          </button>
        </template>
        <RouterLink v-else class="header-login" to="/login">
          <svg class="nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="12" cy="8" r="3.6" />
            <path d="M4.5 20c1.2-3.4 4-5.2 7.5-5.2s6.3 1.8 7.5 5.2" />
          </svg>
          登录
        </RouterLink>
      </div>

      <button
        class="nav-toggle"
        :class="{ 'is-open': mobileMenuOpen }"
        type="button"
        :aria-expanded="mobileMenuOpen"
        aria-controls="mobile-nav"
        :aria-label="mobileMenuOpen ? '关闭导航菜单' : '打开导航菜单'"
        @click="toggleMobileMenu"
      >
        <span></span>
        <span></span>
        <span></span>
      </button>
    </div>
  </header>

  <Transition name="drawer">
    <div v-if="mobileMenuOpen" class="mobile-drawer">
      <div class="mobile-drawer-scrim" @click="closeMobileMenu"></div>
      <aside id="mobile-nav" class="mobile-drawer-panel" aria-label="移动端导航">
        <header class="mobile-drawer-head">
          <span class="mobile-drawer-title">MENU · 导航</span>
          <button
            class="mobile-drawer-close"
            type="button"
            aria-label="关闭导航菜单"
            @click="closeMobileMenu"
          >
            ×
          </button>
        </header>

        <form class="mobile-search" role="search" @submit.prevent="submitSearch">
          <button type="submit" aria-label="搜索">
            <PixelIcon name="search" :size="16" />
          </button>
          <input
            v-model="keyword"
            type="search"
            placeholder="搜索文章…"
            aria-label="搜索文章"
          />
        </form>

        <nav class="mobile-nav-list" aria-label="主导航">
          <RouterLink class="mobile-nav-link" to="/" @click="closeMobileMenu">
            <PixelIcon name="home" :size="16" />
            <span>首页</span>
          </RouterLink>
          <RouterLink class="mobile-nav-link" to="/ranking" @click="closeMobileMenu">
            <PixelIcon name="ranking" :size="16" />
            <span>排行榜</span>
          </RouterLink>
          <RouterLink class="mobile-nav-link" to="/arena" @click="closeMobileMenu">
            <PixelIcon name="arena" :size="16" />
            <span>赛博斗蛐蛐</span>
          </RouterLink>
          <RouterLink class="mobile-nav-link" to="/chat" @click="closeMobileMenu">
            <PixelIcon name="chat" :size="16" />
            <span>聊天室</span>
          </RouterLink>
        </nav>

        <section class="mobile-sec">
          <h3 class="mobile-sec-title">分类</h3>
          <div class="mobile-chips">
            <button
              type="button"
              class="mobile-chip is-root"
              @click="goCategory(0)"
            >
              全部分类
            </button>
            <button
              v-for="item in categoryMenuItems"
              :key="item.id"
              type="button"
              class="mobile-chip"
              :class="{ 'is-root': item.depth === 0, 'is-sub': item.depth > 0 }"
              @click="goCategory(item.id)"
            >
              {{ item.name }}
            </button>
            <p v-if="site.categories.length === 0" class="mobile-sec-empty">暂无分类</p>
          </div>
        </section>

        <section class="mobile-sec">
          <h3 class="mobile-sec-title">标签</h3>
          <div class="mobile-chips">
            <button
              v-for="tag in site.tags"
              :key="tag.id"
              type="button"
              class="mobile-chip is-tag"
              @click="goTag(tag.id)"
            >
              #{{ tag.name }}
            </button>
            <p v-if="site.tags.length === 0" class="mobile-sec-empty">暂无标签</p>
          </div>
        </section>

        <section class="mobile-sec mobile-account">
          <h3 class="mobile-sec-title">账号</h3>
          <template v-if="user">
            <RouterLink
              class="mobile-nav-link"
              :to="{ name: 'settings' }"
              @click="closeMobileMenu"
            >
              <img
                v-if="myProfile?.avatar"
                class="mobile-avatar-img"
                :src="myProfile.avatar"
                alt=""
              />
              <span v-else class="mobile-avatar">{{ userInitial }}</span>
              <span>{{ headerNickname || "账号设置" }}</span>
            </RouterLink>
            <a
              v-if="user.has_admin_access || user.is_admin || user.role === 1"
              class="mobile-nav-link is-accent"
              :href="adminUrl"
              target="_blank"
              rel="noopener"
            >
              后台管理
            </a>
            <button
              class="mobile-nav-link mobile-logout"
              type="button"
              @click="onMobileLogout"
            >
              退出登录
            </button>
          </template>
          <RouterLink
            v-else
            class="mobile-nav-link is-accent"
            to="/login"
            @click="closeMobileMenu"
          >
            <PixelIcon name="user" :size="16" />
            <span>登录 / 注册</span>
          </RouterLink>
        </section>
      </aside>
    </div>
  </Transition>

  <RouterView v-slot="{ Component, route: viewRoute }">
    <Transition name="page" mode="out-in">
      <component :is="Component" :key="viewRoute.path" />
    </Transition>
  </RouterView>

  <footer class="site-footer">
    <div class="container footer-inner">
      <span>© 2026 {{ siteConfig.title }} · {{ siteConfig.subtitle }}</span>
      <nav class="footer-links" aria-label="协议与规则">
        <RouterLink to="/legal/user-agreement">用户协议</RouterLink>
        <RouterLink to="/legal/privacy-policy">隐私政策</RouterLink>
        <RouterLink to="/legal/community-convention">社区公约</RouterLink>
      </nav>
      <span class="footer-dim">
        举报与投诉：{{ siteConfig.report_email || "report@example.com" }} · Vue · Gin · GORM
      </span>
    </div>
  </footer>
</template>
