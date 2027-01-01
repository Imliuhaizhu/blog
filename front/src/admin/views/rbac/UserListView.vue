<script setup>
import { computed, h, onMounted, ref } from "vue";
import {
  NButton,
  NCard,
  NCheckbox,
  NCheckboxGroup,
  NDataTable,
  NInput,
  NModal,
  NPagination,
  NPopconfirm,
  NSelect,
  NSpace,
  NTabPane,
  NTabs,
  NTag,
  useMessage,
} from "naive-ui";
import {
  assignUserRoles,
  fetchAdminUsers,
  fetchMyPermissions,
  fetchRoles,
  updateUserIdentity,
} from "../../api/rbac";
import {
  fetchAdminChatBanList,
  unbanChatUser,
  unmuteChatUser,
} from "../../api/chat";
import UserModerationModals from "../../components/UserModerationModals.vue";

const message = useMessage();

const activeTab = ref("users");
const list = ref([]);
const total = ref(0);
const loading = ref(false);
const acting = ref("");
const keyword = ref("");
const appliedKeyword = ref("");
const roleFilter = ref(0);
const page = ref(1);
const pageSize = ref(20);
const banList = ref([]);
const banListLoading = ref(false);

const roles = ref([]);
const assignVisible = ref(false);
const assigning = ref(false);
const currentUser = ref(null);
const selectedRoleIds = ref([]);
const moderationRef = ref(null);

const canUpdateIdentity = ref(false);
const identityVisible = ref(false);
const identitySaving = ref(false);
const identityTarget = ref(null);
const identityItems = ref([]);
const identityCustomInput = ref("");

const roleFilterOptions = computed(() => [
  { label: "全部角色", value: 0 },
  ...roles.value.map((role) => ({ label: role.name, value: role.id })),
]);

function formatMinute(value) {
  if (!value) {
    return "-";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "-";
  }
  const pad = (n) => String(n).padStart(2, "0");
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function formatRemaining(value) {
  if (!value) {
    return "-";
  }
  const end = new Date(value).getTime();
  if (Number.isNaN(end)) {
    return "-";
  }
  const diff = end - Date.now();
  if (diff <= 0) {
    return "已到期";
  }
  const totalMinutes = Math.ceil(diff / 60000);
  const days = Math.floor(totalMinutes / 1440);
  const hours = Math.floor((totalMinutes % 1440) / 60);
  const minutes = totalMinutes % 60;
  const parts = [];
  if (days > 0) parts.push(`${days} 天`);
  if (hours > 0) parts.push(`${hours} 小时`);
  if (minutes > 0 && days === 0) parts.push(`${minutes} 分钟`);
  return parts.join(" ") || "1 分钟内";
}

function isRowBanned(row) {
  return row.status === "banned";
}

function isRowMuted(row) {
  return Boolean(
    row.muted_until && new Date(row.muted_until).getTime() > Date.now()
  );
}

function renderStatus(row) {
  if (isRowBanned(row)) {
    if (!row.banned_until) {
      return h(
        NTag,
        { size: "small", bordered: false, type: "error" },
        { default: () => "永久封禁" }
      );
    }
    return h("div", { class: "status-row" }, [
      h(
        NTag,
        { size: "small", bordered: false, type: "error" },
        { default: () => "限时封禁" }
      ),
      h(
        "span",
        { class: "status-remaining" },
        `剩余 ${formatRemaining(row.banned_until)}`
      ),
    ]);
  }
  if (isRowMuted(row)) {
    return h("div", { class: "status-row" }, [
      h(
        NTag,
        { size: "small", bordered: false, type: "warning" },
        { default: () => "禁言中" }
      ),
      h(
        "span",
        { class: "status-remaining" },
        `剩余 ${formatRemaining(row.muted_until)}`
      ),
    ]);
  }
  return h(
    NTag,
    { size: "small", bordered: false, type: "success" },
    { default: () => "正常" }
  );
}

function renderActions(row) {
  const buttons = [
    h(
      NButton,
      {
        size: "small",
        type: "primary",
        secondary: true,
        onClick: () => openAssign(row),
      },
      { default: () => "分配角色" }
    ),
  ];
  if (canUpdateIdentity.value) {
    buttons.push(
      h(
        NButton,
        {
          size: "small",
          type: "success",
          secondary: true,
          onClick: () => openIdentity(row),
        },
        { default: () => "设置身份" }
      )
    );
  }
  buttons.push(
    h(
      NButton,
      {
        text: true,
        type: "primary",
        size: "small",
        onClick: () => openUserMessages(row),
      },
      { default: () => "查看发言" }
    ),
    h(
      NButton,
      {
        text: true,
        type: "info",
        size: "small",
        onClick: () => openUserComments(row),
      },
      { default: () => "查看评论" }
    )
  );
  if (!row.is_admin) {
    if (isRowBanned(row)) {
      buttons.push(
        h(
          NButton,
          {
            text: true,
            type: "success",
            size: "small",
            loading: acting.value === `ban-unban-${row.id}`,
            onClick: () => unbanUser(row),
          },
          { default: () => "解除封禁" }
        )
      );
    } else {
      if (isRowMuted(row)) {
        buttons.push(
          h(
            NButton,
            {
              text: true,
              type: "success",
              size: "small",
              loading: acting.value === `mute-unmute-${row.id}`,
              onClick: () => unmuteUser(row),
            },
            { default: () => "解除禁言" }
          )
        );
      } else {
        buttons.push(
          h(
            NButton,
            {
              text: true,
              type: "warning",
              size: "small",
              onClick: () => openMute(row),
            },
            { default: () => "禁言" }
          )
        );
      }
      buttons.push(
        h(
          NButton,
          {
            text: true,
            type: "error",
            size: "small",
            onClick: () => openBan(row),
          },
          { default: () => "封禁" }
        )
      );
    }
  }
  return h(
    NSpace,
    { size: 8, align: "center", wrap: true },
    { default: () => buttons }
  );
}

const columns = [
  {
    title: "用户",
    key: "user",
    minWidth: 200,
    render(row) {
      return h(NSpace, { vertical: true, size: 0 }, {
        default: () => [
          h("div", { class: "user-nickname" }, row.nickname),
          h(
            "div",
            { class: "user-meta" },
            `${row.id} · ${row.email || "邮箱不可用"}`
          ),
        ],
      });
    },
  },
  {
    title: "身份标识",
    key: "identities",
    minWidth: 180,
    render(row) {
      const identities = Array.isArray(row.identities) ? row.identities : [];
      if (!identities.length) {
        return h(
          NTag,
          { size: "small", bordered: false },
          { default: () => "普通读者" }
        );
      }
      const customNames = new Set(
        (row.selected_identities || [])
          .filter((item) => item.role_id === 0)
          .map((item) => item.name)
      );
      return h(
        NSpace,
        { size: 4, wrap: true },
        {
          default: () =>
            identities.map((name, idx) =>
              h(
                NTag,
                {
                  key: `${name}-${idx}`,
                  size: "small",
                  bordered: false,
                  type: customNames.has(name) ? "success" : "primary",
                },
                { default: () => name }
              )
            ),
        }
      );
    },
  },
  {
    title: "角色",
    key: "roles",
    minWidth: 180,
    render(row) {
      if (!row.roles || row.roles.length === 0) {
        return h(
          NTag,
          { size: "small", bordered: false },
          { default: () => "读者 · 无后台权限" }
        );
      }
      return h(NSpace, { size: 4 }, {
        default: () =>
          row.roles.map((role) =>
            h(
              NTag,
              {
                key: role.id,
                size: "small",
                bordered: false,
                type: role.code === "admin" ? "primary" : "info",
              },
              {
                default: () =>
                  role.status === 1 ? role.name : `${role.name}（停用）`,
              }
            )
          ),
      });
    },
  },
  {
    title: "状态",
    key: "status",
    width: 190,
    render: renderStatus,
  },
  {
    title: "注册时间",
    key: "created_at",
    width: 150,
    render(row) {
      return formatMinute(row.created_at);
    },
  },
  {
    title: "操作",
    key: "actions",
    width: 340,
    render: renderActions,
  },
];

function formatDate(value) {
  if (!value) {
    return "-";
  }
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function renderBanType(row) {
  const permanent = Boolean(row.banned_forever);
  return h(
    NTag,
    { size: "small", bordered: false, type: permanent ? "error" : "warning" },
    { default: () => (permanent ? "永久封禁" : "限时封禁") }
  );
}

function renderBanActions(row) {
  return h(
    NPopconfirm,
    { onPositiveClick: () => unbanUser(row) },
    {
      trigger: () =>
        h(
          NButton,
          {
            text: true,
            type: "success",
            size: "small",
            loading: acting.value === `ban-unban-${row.user_id}`,
          },
          { default: () => "解除封禁" }
        ),
      default: () =>
        `确定将用户 ${row.username} 移出黑名单吗？解除后该用户需重新登录才能恢复发言。`,
    }
  );
}

const banListColumns = [
  {
    title: "用户",
    key: "username",
    minWidth: 160,
    render(row) {
      return h("div", [
        h("div", row.username || "未知用户"),
        h("div", { class: "user-meta" }, `ID: ${row.user_id}`),
      ]);
    },
  },
  {
    title: "封禁类型",
    key: "banned_forever",
    width: 110,
    render: renderBanType,
  },
  {
    title: "封禁原因",
    key: "ban_reason",
    minWidth: 180,
    render: (row) => h("div", { class: "ban-reason" }, row.ban_reason || "-"),
  },
  {
    title: "封禁时间",
    key: "banned_at",
    width: 170,
    render: (row) => formatDate(row.banned_at),
  },
  {
    title: "到期时间",
    key: "banned_until",
    width: 170,
    render: (row) =>
      row.banned_forever ? "永久有效" : formatDate(row.banned_until),
  },
  {
    title: "剩余时间",
    key: "remaining",
    width: 130,
    render: (row) =>
      row.banned_forever ? "永久" : formatRemaining(row.banned_until),
  },
  {
    title: "操作",
    key: "actions",
    width: 110,
    render: renderBanActions,
  },
];

async function loadRoles() {
  try {
    const data = await fetchRoles();
    roles.value = data.list ?? [];
  } catch {
    roles.value = [];
  }
}

async function loadUsers() {
  loading.value = true;
  try {
    const data = await fetchAdminUsers({
      keyword: appliedKeyword.value,
      roleId: roleFilter.value,
      page: page.value,
      pageSize: pageSize.value,
    });
    list.value = data.list ?? [];
    total.value = data.total ?? 0;
  } catch (err) {
    message.error(err.message);
    list.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

function search() {
  appliedKeyword.value = keyword.value.trim();
  page.value = 1;
  loadUsers();
}

function reset() {
  keyword.value = "";
  appliedKeyword.value = "";
  roleFilter.value = 0;
  page.value = 1;
  loadUsers();
}

function onRoleFilterChange() {
  page.value = 1;
  loadUsers();
}

function onPageChange(nextPage) {
  page.value = nextPage;
  loadUsers();
}

function openAssign(row) {
  currentUser.value = row;
  // 已停用角色不能继续分配，勾选列表里只保留启用中的角色。
  selectedRoleIds.value = (row.roles || [])
    .filter((role) => role.status === 1)
    .map((role) => role.id);
  assignVisible.value = true;
}

function canAddIdentity() {
  return identityItems.value.length < 3;
}

function hasSelectedRole(roleId) {
  return identityItems.value.some((item) => item.role_id === roleId);
}

function toggleIdentityRole(role) {
  if (identitySaving.value) {
    return;
  }
  const idx = identityItems.value.findIndex((item) => item.role_id === role.id);
  if (idx >= 0) {
    identityItems.value.splice(idx, 1);
    return;
  }
  if (!canAddIdentity()) {
    message.warning("最多选择 3 个身份标识");
    return;
  }
  identityItems.value.push({ role_id: role.id, name: role.name });
}

function addCustomIdentity() {
  if (identitySaving.value) {
    return;
  }
  const name = identityCustomInput.value.trim();
  if (!name) {
    message.warning("请输入自定义头衔");
    return;
  }
  if ([...name].length > 20) {
    message.warning("自定义头衔不能超过 20 个字");
    return;
  }
  if (!canAddIdentity()) {
    message.warning("最多选择 3 个身份标识");
    return;
  }
  if (identityItems.value.some((item) => item.name === name)) {
    message.warning("身份标识不能重复");
    return;
  }
  identityItems.value.push({ role_id: 0, name });
  identityCustomInput.value = "";
}

function removeIdentityItem(idx) {
  if (identitySaving.value) {
    return;
  }
  identityItems.value.splice(idx, 1);
}

function openIdentity(row) {
  identityTarget.value = row;
  identityItems.value = (row.selected_identities || []).map((item) => ({
    role_id: item.role_id || 0,
    name: item.name || "",
  }));
  identityCustomInput.value = "";
  identityVisible.value = true;
}

async function submitIdentity() {
  if (identitySaving.value || !identityTarget.value) {
    return;
  }
  identitySaving.value = true;
  try {
    await updateUserIdentity({
      user_id: identityTarget.value.id,
      identities: identityItems.value.map((item) => ({
        role_id: item.role_id || 0,
        name: item.name,
      })),
    });
    message.success("身份标识已更新");
    identityVisible.value = false;
    await loadUsers();
  } catch (err) {
    message.error(err.message);
  } finally {
    identitySaving.value = false;
  }
}

function openUserMessages(row) {
  moderationRef.value?.openMessages({
    userId: row.id,
    username: row.nickname || "",
  });
}

function openUserComments(row) {
  moderationRef.value?.openComments({
    userId: row.id,
    username: row.nickname || "",
  });
}

function openMute(row) {
  moderationRef.value?.openMute({
    userId: row.id,
    username: row.nickname || "",
  });
}

function openBan(row) {
  moderationRef.value?.openBan({
    userId: row.id,
    username: row.nickname || "",
  });
}

async function unmuteUser(row) {
  if (acting.value) {
    return;
  }
  acting.value = `mute-unmute-${row.id}`;
  try {
    await unmuteChatUser(row.id);
    message.success(`已解除用户 ${row.nickname} 的禁言`);
    await loadUsers();
  } catch (err) {
    message.error(err.message || "解除禁言失败");
  } finally {
    acting.value = "";
  }
}

async function unbanUser(row) {
  if (acting.value) {
    return;
  }
  const userId = row.id ?? row.user_id;
  const name = row.nickname || row.username || "";
  acting.value = `ban-unban-${userId}`;
  try {
    await unbanChatUser(userId);
    message.success(`已将用户 ${name} 移出黑名单`);
    await refreshAfterModeration();
  } catch (err) {
    message.error(err.message || "解除封禁失败");
  } finally {
    acting.value = "";
  }
}

async function loadBanList() {
  banListLoading.value = true;
  try {
    const data = await fetchAdminChatBanList({ limit: 100 });
    banList.value = data.list ?? [];
  } catch (err) {
    message.error(err.message || "加载黑名单失败");
    banList.value = [];
  } finally {
    banListLoading.value = false;
  }
}

async function refreshAfterModeration() {
  await Promise.all([loadUsers(), loadBanList()]);
}

function onTabChange(name) {
  activeTab.value = name;
  if (name === "banlist") {
    loadBanList();
  }
}

async function submitAssign() {
  if (assigning.value || !currentUser.value) {
    return;
  }
  assigning.value = true;
  try {
    await assignUserRoles({
      user_id: currentUser.value.id,
      role_ids: selectedRoleIds.value,
    });
    message.success("分配角色成功");
    assignVisible.value = false;
    await loadUsers();
  } catch (err) {
    message.error(err.message);
  } finally {
    assigning.value = false;
  }
}

async function loadPermissions() {
  try {
    const data = await fetchMyPermissions();
    const codes = Array.isArray(data?.permissions) ? data.permissions : [];
    canUpdateIdentity.value =
      Boolean(data?.is_admin) || codes.includes("user:update-identity");
  } catch {
    canUpdateIdentity.value = false;
  }
}

onMounted(async () => {
  await loadPermissions();
  await loadRoles();
  await Promise.all([loadUsers(), loadBanList()]);
});
</script>

<template>
  <n-card title="用户管理">
    <template #header-extra>
      <span class="page-hint">角色决定后台权限，修改后用户旧登录态失效</span>
    </template>

    <n-tabs :value="activeTab" type="line" @update:value="onTabChange">
      <n-tab-pane name="users" tab="用户列表">
        <n-space align="center" style="margin-bottom: 16px">
          <n-input
            v-model:value="keyword"
            placeholder="搜索用户 ID / 昵称 / 邮箱"
            clearable
            style="width: 240px"
            @keyup.enter="search"
          />
          <n-select
            v-model:value="roleFilter"
            :options="roleFilterOptions"
            style="width: 190px"
            @update:value="onRoleFilterChange"
          />
          <n-button type="primary" secondary @click="search">查询</n-button>
          <n-button @click="reset">重置</n-button>
          <span class="page-hint">共 {{ total }} 位用户</span>
        </n-space>

        <n-data-table
          size="small"
          :columns="columns"
          :data="list"
          :loading="loading"
          :row-key="(row) => row.id"
          :single-line="false"
          :scroll-x="1280"
          :pagination="false"
        />

        <div class="pager">
          <n-pagination
            v-model:page="page"
            :page-size="pageSize"
            :item-count="total"
            :page-slot="5"
            @update:page="onPageChange"
          />
        </div>
      </n-tab-pane>

      <n-tab-pane name="banlist" :tab="`黑名单（${banList.length}）`">
        <div class="ban-toolbar">
          <n-button :loading="banListLoading" @click="loadBanList">刷新黑名单</n-button>
          <span class="page-hint">
            永久封禁长期有效；限时封禁到期后自动失效，解除封禁后用户需重新登录
          </span>
        </div>
        <n-data-table
          size="small"
          :columns="banListColumns"
          :data="banList"
          :loading="banListLoading"
          :row-key="(row) => row.user_id"
          :single-line="false"
          :scroll-x="1040"
          :pagination="false"
        />
      </n-tab-pane>
    </n-tabs>

    <n-modal
      v-model:show="assignVisible"
      preset="card"
      :title="currentUser ? `分配角色 · ${currentUser.nickname}` : '分配角色'"
      style="width: 480px"
      :mask-closable="false"
    >
      <p class="modal-desc">
        一个用户可以挂多个角色，权限取并集；保存后自动递增 token_version，需要重新登录生效。
      </p>
      <n-checkbox-group v-model:value="selectedRoleIds">
        <n-space vertical :size="10">
          <n-checkbox
            v-for="role in roles"
            :key="role.id"
            :value="role.id"
            :disabled="role.status !== 1"
            :label="`${role.name}（${role.code}）${role.status !== 1 ? ' · 已停用' : ''}`"
          />
          <span v-if="roles.length === 0" class="page-hint">暂无可分配的角色</span>
        </n-space>
      </n-checkbox-group>
      <p class="modal-desc">不勾选任何角色即为读者，无法访问后台。</p>
      <template #footer>
        <n-space justify="end">
          <n-button @click="assignVisible = false">取消</n-button>
          <n-button type="primary" :loading="assigning" @click="submitAssign">
            保存分配
          </n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal
      v-model:show="identityVisible"
      preset="card"
      :title="
        identityTarget
          ? `设置身份标识 · ${identityTarget.nickname}`
          : '设置身份标识'
      "
      style="width: 480px"
      :mask-closable="false"
    >
      <p class="modal-desc">
        当前展示：{{
          identityTarget?.identities?.length
            ? identityTarget.identities.join("、")
            : "无（普通读者）"
        }}；未显式选择时默认展示：{{
          identityTarget?.default_identities?.length
            ? identityTarget.default_identities.join("、")
            : "无"
        }}。
      </p>
      <p class="modal-desc">
        按所选顺序最多展示 3 个身份：可从该用户拥有的启用角色中选择，也可手动添加自定义头衔；全部移除后保存即恢复默认角色身份。
      </p>
      <div class="identity-selected">
        <span v-if="!identityItems.length" class="page-hint">
          暂未选择，保存后展示默认角色身份
        </span>
        <n-tag
          v-for="(item, idx) in identityItems"
          :key="`${item.role_id}-${item.name}-${idx}`"
          closable
          :type="item.role_id > 0 ? 'primary' : 'success'"
          @close="removeIdentityItem(idx)"
        >
          {{ item.name }}{{ item.role_id > 0 ? "" : "（自定义）" }}
        </n-tag>
      </div>
      <div class="identity-field">
        <span>可选角色</span>
        <n-space :size="6" wrap>
          <n-button
            v-for="role in (identityTarget?.roles || []).filter((role) => role.status === 1)"
            :key="role.id"
            size="small"
            :type="hasSelectedRole(role.id) ? 'primary' : 'default'"
            :secondary="!hasSelectedRole(role.id)"
            :disabled="!hasSelectedRole(role.id) && !canAddIdentity()"
            @click="toggleIdentityRole(role)"
          >
            {{ role.name }}
          </n-button>
          <span
            v-if="!(identityTarget?.roles || []).some((role) => role.status === 1)"
            class="page-hint"
          >
            该用户暂无启用角色
          </span>
        </n-space>
      </div>
      <div class="identity-field identity-custom-field">
        <span>自定义头衔</span>
        <n-space :size="8" align="center">
          <n-input
            v-model:value="identityCustomInput"
            maxlength="20"
            show-count
            clearable
            placeholder="如：博客站长"
            style="width: 240px"
            @keyup.enter="addCustomIdentity"
          />
          <n-button size="small" :disabled="!canAddIdentity()" @click="addCustomIdentity">
            添加
          </n-button>
        </n-space>
      </div>
      <template #footer>
        <n-space justify="end">
          <n-button @click="identityVisible = false">取消</n-button>
          <n-button
            type="primary"
            :loading="identitySaving"
            @click="submitIdentity"
          >
            保存
          </n-button>
        </n-space>
      </template>
    </n-modal>

    <UserModerationModals ref="moderationRef" @changed="refreshAfterModeration" />
  </n-card>
</template>

<style scoped>
.page-hint {
  color: #a185a2;
  font-size: 12px;
}

.user-nickname {
  font-weight: 600;
}

.user-meta {
  color: #8a7388;
  font-size: 12px;
}

.status-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.status-remaining {
  color: #999;
  font-size: 12px;
}

.pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.ban-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.ban-reason {
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.modal-desc {
  margin: 0 0 12px;
  color: #8a7388;
  font-size: 12px;
}

.modal-desc:last-of-type {
  margin-top: 12px;
}

.identity-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  color: #5a435c;
  font-size: 13px;
}

.identity-selected {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-height: 24px;
  margin-bottom: 12px;
}

.identity-custom-field {
  margin-top: 12px;
}
</style>
