<script setup>
import { h, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import {
  NButton,
  NCard,
  NDataTable,
  NInput,
  NPagination,
  NPopconfirm,
  NSelect,
  NSpace,
  NStatistic,
  NSwitch,
  NTabPane,
  NTabs,
  NTag,
  useMessage,
} from "naive-ui";
import {
  deleteAdminChatMessage,
  fetchAdminChatMessages,
  fetchAdminChatMuted,
  fetchAdminChatOnline,
  fetchAdminChatReports,
  fetchAdminChatSettings,
  fetchAdminChatStats,
  handleAdminChatReport,
  kickChatUser,
  setAdminGlobalMute,
  unmuteChatUser,
} from "../../api/chat";
import UserModerationModals from "../../components/UserModerationModals.vue";

const MSG_PAGE_SIZE = 10;
const ONLINE_POLL_INTERVAL = 5000;

const message = useMessage();

const activeTab = ref("online");
const onlineUsers = ref([]);
const onlineLoading = ref(false);
const globalMuted = ref(false);
const globalMuteLoading = ref(false);
let onlineTimer = null;
const stats = reactive({
  online_count: 0,
  online_connections: 0,
  total_messages: 0,
  today_messages: 0,
  normal_messages: 0,
  deleted_messages: 0,
  total_reports: 0,
  pending_reports: 0,
  muted_users: 0,
  banned_users: 0,
});

const reports = ref([]);
const reportsLoading = ref(false);
const reportStatus = ref(-1);
const reportStatusOptions = [
  { label: "全部工单", value: -1 },
  { label: "待处理", value: 0 },
  { label: "已处置", value: 1 },
  { label: "已驳回", value: 2 },
];

const msgList = ref([]);
const msgTotal = ref(0);
const msgPage = ref(1);
const msgLoading = ref(false);
const keyword = ref("");
const msgStatus = ref(-1);
const msgStatusOptions = [
  { label: "全部消息", value: -1 },
  { label: "正常", value: 1 },
  { label: "已删除", value: 0 },
];

const acting = ref("");
const moderationRef = ref(null);
const mutedList = ref([]);
const mutedLoading = ref(false);

function formatDate(value) {
  if (!value) {
    return "-";
  }
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function renderContent(content) {
  return h(
    "div",
    {
      style: {
        whiteSpace: "pre-wrap",
        wordBreak: "break-word",
        lineHeight: "1.6",
      },
    },
    content
  );
}

function renderUser(username, userId, identities = []) {
  const tags = (Array.isArray(identities) ? identities : [])
    .filter((item) => String(item || "").trim())
    .slice(0, 3)
    .map((identity) =>
      h(
        NTag,
        { size: "tiny", bordered: false, type: "primary" },
        { default: () => identity }
      )
    );
  return h("div", [
    h("div", { style: { display: "flex", alignItems: "center", gap: "6px", flexWrap: "wrap" } }, [
      h("span", username || "未知用户"),
      ...tags,
    ]),
    h(
      "div",
      { style: { color: "#999", fontSize: "12px" } },
      `ID: ${userId}`
    ),
  ]);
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

function renderReportStatus(row) {
  const map = {
    0: { text: "待处理", type: "warning" },
    1: { text: "已处置", type: "success" },
    2: { text: "已驳回", type: "default" },
  };
  const info = map[row.status] || map[0];
  return h(
    NTag,
    { size: "small", type: info.type, bordered: false },
    { default: () => info.text }
  );
}

function renderMessageStatus(row) {
  const deleted = row.status === 0;
  return h(
    NTag,
    { size: "small", type: deleted ? "error" : "success", bordered: false },
    { default: () => (deleted ? "已删除" : "正常") }
  );
}

function openMuteModal({ userId, username, reportId = null }) {
  moderationRef.value?.openMute({ userId, username, reportId });
}

function openBanModal({ userId, username }) {
  moderationRef.value?.openBan({ userId, username });
}

function renderReportActions(row) {
  if (row.status !== 0) {
    return h("span", { style: { color: "#999" } }, "-");
  }
  const buttons = [
    h(
      NPopconfirm,
      {
        onPositiveClick: () => deleteReportMessage(row),
      },
      {
        trigger: () =>
          h(
            NButton,
            {
              text: true,
              type: "error",
              size: "small",
              loading: acting.value === `report-delete-${row.id}`,
            },
            { default: () => "删除消息" }
          ),
        default: () => "确定删除这条消息并完成举报处置吗？",
      }
    ),
    h(
      NButton,
      {
        text: true,
        type: "warning",
        size: "small",
        disabled: row.message_user_id <= 0,
        onClick: () =>
          openMuteModal({
            userId: row.message_user_id,
            username: row.message_username,
            reportId: row.id,
          }),
      },
      { default: () => "禁言" }
    ),
    h(
      NPopconfirm,
      {
        onPositiveClick: () => dismissReport(row),
      },
      {
        trigger: () =>
          h(
            NButton,
            {
              text: true,
              type: "primary",
              size: "small",
              loading: acting.value === `report-dismiss-${row.id}`,
            },
            { default: () => "驳回" }
          ),
        default: () => "确定驳回这条举报吗？",
      }
    ),
  ];
  return h(
    NSpace,
    { size: 8, align: "center", wrap: true },
    { default: () => buttons }
  );
}

const reportColumns = [
  { title: "ID", key: "id", width: 70 },
  { title: "举报人ID", key: "reporter_id", width: 120 },
  {
    title: "被举报消息",
    key: "message_content",
    minWidth: 240,
    render: (row) =>
      h("div", [
        renderContent(row.message_content || "（消息已不存在）"),
        row.message_status === 0
          ? h(
              NTag,
              { size: "tiny", type: "error", bordered: false },
              { default: () => "已删除" }
            )
          : null,
      ]),
  },
  {
    title: "消息作者",
    key: "message_username",
    minWidth: 130,
    render: (row) => renderUser(row.message_username, row.message_user_id),
  },
  {
    title: "举报理由",
    key: "reason",
    minWidth: 180,
    render: (row) => renderContent(row.reason),
  },
  {
    title: "状态",
    key: "status",
    width: 90,
    render: renderReportStatus,
  },
  {
    title: "举报时间",
    key: "created_at",
    width: 170,
    render: (row) => formatDate(row.created_at),
  },
  {
    title: "处置时间",
    key: "handled_at",
    width: 170,
    render: (row) => formatDate(row.handled_at),
  },
  {
    title: "操作",
    key: "actions",
    width: 230,
    render: renderReportActions,
  },
];

function renderMessageActions(row) {
  const buttons = [];
  if (row.status === 1) {
    buttons.push(
      h(
        NPopconfirm,
        { onPositiveClick: () => deleteMessage(row) },
        {
          trigger: () =>
            h(
              NButton,
              {
                text: true,
                type: "error",
                size: "small",
                loading: acting.value === `msg-delete-${row.id}`,
              },
              { default: () => "删除" }
            ),
          default: () => "确定删除这条消息吗？删除后在线用户会立即看不到该消息。",
        }
      )
    );
  }
  buttons.push(
    h(
      NButton,
      {
        text: true,
        type: "warning",
        size: "small",
        onClick: () =>
          openMuteModal({ userId: row.user_id, username: row.username }),
      },
      { default: () => "禁言" }
    )
  );
  buttons.push(
    h(
      NPopconfirm,
      { onPositiveClick: () => kickUser(row) },
      {
        trigger: () =>
          h(
            NButton,
            {
              text: true,
              type: "info",
              size: "small",
              loading: acting.value === `msg-kick-${row.id}`,
            },
            { default: () => "踢下线" }
          ),
        default: () => `确定把用户 ${row.username} 踢下线吗？`,
      }
    )
  );
  buttons.push(
    h(
      NButton,
      {
        text: true,
        type: "error",
        size: "small",
        onClick: () => openBanModal({ userId: row.user_id, username: row.username }),
      },
      { default: () => "封禁" }
    )
  );
  return h(
    NSpace,
    { size: 8, align: "center", wrap: true },
    { default: () => buttons }
  );
}

const messageColumns = [
  { title: "ID", key: "id", width: 80 },
  {
    title: "发送者",
    key: "username",
    minWidth: 140,
    render: (row) => renderUser(row.username, row.user_id),
  },
  {
    title: "内容",
    key: "content",
    minWidth: 260,
    render: (row) => renderContent(row.content),
  },
  {
    title: "状态",
    key: "status",
    width: 90,
    render: renderMessageStatus,
  },
  {
    title: "发送时间",
    key: "created_at",
    width: 170,
    render: (row) => formatDate(row.created_at),
  },
  {
    title: "操作",
    key: "actions",
    width: 240,
    render: renderMessageActions,
  },
];

function isRowMuted(row) {
  return Boolean(row.muted_until && new Date(row.muted_until).getTime() > Date.now());
}

function renderOnlineStatus(row) {
  if (!isRowMuted(row)) {
    return h(
      NTag,
      { size: "small", type: "success", bordered: false },
      { default: () => "正常" }
    );
  }
  return h("div", { style: { display: "flex", alignItems: "center", gap: "8px" } }, [
    h(
      NTag,
      { size: "small", type: "warning", bordered: false },
      { default: () => "禁言中" }
    ),
    h(
      "span",
      { style: { color: "#999", fontSize: "12px" } },
      `剩余 ${formatRemaining(row.muted_until)}`
    ),
  ]);
}

function renderOnlineActions(row) {
  const muted = isRowMuted(row);
  const buttons = [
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
    muted
      ? h(
          NButton,
          {
            text: true,
            type: "success",
            size: "small",
            loading: acting.value === `mute-unmute-${row.user_id}`,
            onClick: () => unmuteUser(row),
          },
          { default: () => "解除禁言" }
        )
      : h(
          NButton,
          {
            text: true,
            type: "warning",
            size: "small",
            onClick: () =>
              openMuteModal({ userId: row.user_id, username: row.username }),
          },
          { default: () => "禁言" }
        ),
    h(
      NPopconfirm,
      { onPositiveClick: () => kickOnlineUser(row) },
      {
        trigger: () =>
          h(
            NButton,
            {
              text: true,
              type: "info",
              size: "small",
              loading: acting.value === `online-kick-${row.user_id}`,
            },
            { default: () => "踢下线" }
          ),
        default: () => `确定把用户 ${row.username} 踢下线吗？`,
      }
    ),
    h(
      NButton,
      {
        text: true,
        type: "error",
        size: "small",
        onClick: () =>
          openBanModal({ userId: row.user_id, username: row.username }),
      },
      { default: () => "封禁" }
    ),
  ];
  return h(
    NSpace,
    { size: 8, align: "center", wrap: true },
    { default: () => buttons }
  );
}

const onlineColumns = [
  {
    title: "用户",
    key: "username",
    minWidth: 160,
    render: (row) => renderUser(row.username, row.user_id, row.identities),
  },
  {
    title: "状态",
    key: "status",
    width: 170,
    render: renderOnlineStatus,
  },
  {
    title: "在线连接数",
    key: "connections",
    width: 110,
    render: (row) => `${row.connections} 个连接`,
  },
  {
    title: "上线时间",
    key: "connected_at",
    width: 180,
    render: (row) => formatDate(row.connected_at),
  },
  {
    title: "操作",
    key: "actions",
    width: 310,
    render: renderOnlineActions,
  },
];

function renderMutedActions(row) {
  return h(
    NButton,
    {
      text: true,
      type: "success",
      size: "small",
      loading: acting.value === `mute-unmute-${row.user_id}`,
      onClick: () => unmuteUser(row),
    },
    { default: () => "解除禁言" }
  );
}

const mutedColumns = [
  {
    title: "用户",
    key: "username",
    minWidth: 160,
    render: (row) => renderUser(row.username, row.user_id),
  },
  {
    title: "禁言到期时间",
    key: "muted_until",
    width: 180,
    render: (row) => formatDate(row.muted_until),
  },
  {
    title: "剩余时间",
    key: "remaining",
    width: 140,
    render: (row) => formatRemaining(row.muted_until),
  },
  {
    title: "操作",
    key: "actions",
    width: 120,
    render: renderMutedActions,
  },
];

async function loadStats() {
  try {
    const data = await fetchAdminChatStats();
    Object.assign(stats, data || {});
  } catch (err) {
    message.error(err.message || "加载聊天室统计失败");
  }
}

async function loadChatSettings() {  try {
    const data = await fetchAdminChatSettings();
    globalMuted.value = Boolean(data?.global_muted);
  } catch {
    // 设置加载失败不影响其他管理功能
  }
}

async function toggleGlobalMute(enabled) {
  if (globalMuteLoading.value) {
    return;
  }
  globalMuteLoading.value = true;
  try {
    const data = await setAdminGlobalMute(enabled);
    globalMuted.value = Boolean(data?.global_muted);
    message.success(globalMuted.value ? "已开启全员禁言" : "已关闭全员禁言");
  } catch (err) {
    message.error(err.message || "设置全员禁言失败");
  } finally {
    globalMuteLoading.value = false;
  }
}

async function loadOnlineUsers() {
  if (!onlineLoading.value) {
    onlineLoading.value = true;
  }
  try {
    const data = await fetchAdminChatOnline();
    onlineUsers.value = data.list ?? [];
    stats.online_count = data.online_count ?? onlineUsers.value.length;
    stats.online_connections = data.online_connections ?? 0;
  } catch (err) {
    if (!onlineTimer) {
      message.error(err.message || "加载在线用户失败");
    }
    onlineUsers.value = [];
  } finally {
    onlineLoading.value = false;
  }
}

function openUserMessages(row) {
  moderationRef.value?.openMessages({
    userId: row.user_id,
    username: row.username || "",
  });
}

async function kickOnlineUser(row) {
  acting.value = `online-kick-${row.user_id}`;
  try {
    await kickChatUser(row.user_id);
    message.success(`已将用户 ${row.username} 踢下线`);
    await refreshAfterAction();
  } catch (err) {
    message.error(err.message || "踢下线失败");
  } finally {
    acting.value = "";
  }
}

async function loadReports() {
  reportsLoading.value = true;
  try {
    const data = await fetchAdminChatReports({ status: reportStatus.value, limit: 100 });
    reports.value = data.reports ?? [];
  } catch (err) {
    message.error(err.message || "加载举报工单失败");
    reports.value = [];
  } finally {
    reportsLoading.value = false;
  }
}

async function loadMessages(targetPage = 1) {
  msgPage.value = targetPage;
  msgLoading.value = true;
  try {
    const data = await fetchAdminChatMessages({
      page: targetPage,
      pageSize: MSG_PAGE_SIZE,
      keyword: keyword.value,
      status: msgStatus.value,
    });
    msgList.value = data.list ?? [];
    msgTotal.value = data.total ?? 0;
  } catch (err) {
    message.error(err.message || "加载聊天消息失败");
    msgList.value = [];
    msgTotal.value = 0;
  } finally {
    msgLoading.value = false;
  }
}

async function loadMutedList() {
  mutedLoading.value = true;
  try {
    const data = await fetchAdminChatMuted({ limit: 100 });
    mutedList.value = data.list ?? [];
  } catch (err) {
    message.error(err.message || "加载禁言名单失败");
    mutedList.value = [];
  } finally {
    mutedLoading.value = false;
  }
}

async function unmuteUser(row) {
  acting.value = `mute-unmute-${row.user_id}`;
  try {
    await unmuteChatUser(row.user_id);
    message.success(`已解除用户 ${row.username} 的禁言`);
    await refreshAfterAction();
  } catch (err) {
    message.error(err.message || "解除禁言失败");
  } finally {
    acting.value = "";
  }
}

async function refreshAfterAction() {
  const nextPage =
    msgList.value.length === 1 && msgPage.value > 1
      ? msgPage.value - 1
      : msgPage.value;
  await Promise.all([
    loadStats(),
    loadReports(),
    loadMessages(nextPage),
    loadMutedList(),
    loadOnlineUsers(),
  ]);
}

async function deleteReportMessage(row) {
  acting.value = `report-delete-${row.id}`;
  try {
    await handleAdminChatReport(row.id, { action: "delete" });
    message.success("已删除消息并处置举报");
    await refreshAfterAction();
  } catch (err) {
    message.error(err.message || "处置失败");
  } finally {
    acting.value = "";
  }
}

async function dismissReport(row) {
  acting.value = `report-dismiss-${row.id}`;
  try {
    await handleAdminChatReport(row.id, { action: "dismiss" });
    message.success("已驳回举报");
    await refreshAfterAction();
  } catch (err) {
    message.error(err.message || "处置失败");
  } finally {
    acting.value = "";
  }
}

async function deleteMessage(row) {
  acting.value = `msg-delete-${row.id}`;
  try {
    await deleteAdminChatMessage(row.id);
    message.success("消息已删除");
    await refreshAfterAction();
  } catch (err) {
    message.error(err.message || "删除失败");
  } finally {
    acting.value = "";
  }
}

async function kickUser(row) {
  acting.value = `msg-kick-${row.id}`;
  try {
    await kickChatUser(row.user_id);
    message.success(`已将用户 ${row.username} 踢下线`);
    await refreshAfterAction();
  } catch (err) {
    message.error(err.message || "踢下线失败");
  } finally {
    acting.value = "";
  }
}

function searchMessages() {
  loadMessages(1);
}

function resetMessageFilters() {
  keyword.value = "";
  msgStatus.value = -1;
  loadMessages(1);
}

onMounted(() => {
  Promise.all([
    loadStats(),
    loadReports(),
    loadMessages(1),
    loadMutedList(),
    loadOnlineUsers(),
    loadChatSettings(),
  ]);
  onlineTimer = setInterval(loadOnlineUsers, ONLINE_POLL_INTERVAL);
});

onBeforeUnmount(() => {
  if (onlineTimer) {
    clearInterval(onlineTimer);
    onlineTimer = null;
  }
});
</script>

<template>
  <div class="chat-manage-page">
    <div class="chat-stats-grid">
      <n-card size="small" :bordered="false" class="stat-card">
        <n-statistic label="在线人数" :value="stats.online_count" />
      </n-card>
      <n-card size="small" :bordered="false" class="stat-card">
        <n-statistic label="今日消息" :value="stats.today_messages" />
      </n-card>
      <n-card size="small" :bordered="false" class="stat-card">
        <n-statistic label="消息总数" :value="stats.total_messages" />
      </n-card>
      <n-card size="small" :bordered="false" class="stat-card">
        <n-statistic label="待处理举报" :value="stats.pending_reports" />
      </n-card>
      <n-card size="small" :bordered="false" class="stat-card">
        <n-statistic label="禁言中用户" :value="stats.muted_users" />
      </n-card>
      <n-card size="small" :bordered="false" class="stat-card">
        <n-statistic label="封禁中用户" :value="stats.banned_users" />
      </n-card>
    </div>

    <n-card size="small" :bordered="false" class="global-mute-card">
      <div class="global-mute-row">
        <div>
          <div class="global-mute-title">
            全员禁言
            <n-tag
              size="small"
              :type="globalMuted ? 'error' : 'default'"
              :bordered="false"
            >
              {{ globalMuted ? "已开启" : "未开启" }}
            </n-tag>
          </div>
          <p class="global-mute-desc">
            开启后所有非管理员用户（含当前在线和之后进入聊天室的用户）都不能发言；不会封禁账号，关闭后即可恢复发言。
          </p>
        </div>
        <n-switch
          :value="globalMuted"
          :loading="globalMuteLoading"
          @update:value="toggleGlobalMute"
        />
      </div>
    </n-card>

    <n-card :bordered="false" class="chat-main-card">
      <n-tabs v-model:value="activeTab" type="line">
        <n-tab-pane name="online" :tab="`在线用户（${onlineUsers.length}）`">
          <div class="chat-toolbar">
            <n-button :loading="onlineLoading" @click="loadOnlineUsers">刷新在线列表</n-button>
            <span class="toolbar-tip">
              每 5 秒自动刷新 · 当前在线 {{ onlineUsers.length }} 个账号 · {{ stats.online_connections }} 个连接
            </span>
          </div>
          <n-data-table
            :columns="onlineColumns"
            :data="onlineUsers"
            :loading="onlineLoading"
            :bordered="false"
            :row-key="(row) => row.user_id"
            size="small"
          />
        </n-tab-pane>

        <n-tab-pane name="reports" :tab="`举报工单（待处理 ${stats.pending_reports}）`">
          <div class="chat-toolbar">
            <n-select
              v-model:value="reportStatus"
              :options="reportStatusOptions"
              style="width: 150px"
              @update:value="loadReports"
            />
            <n-button :loading="reportsLoading" @click="loadReports">刷新</n-button>
            <span class="toolbar-tip">共 {{ reports.length }} 条工单</span>
          </div>
          <n-data-table
            :columns="reportColumns"
            :data="reports"
            :loading="reportsLoading"
            :bordered="false"
            :row-key="(row) => row.id"
            size="small"
          />
        </n-tab-pane>

        <n-tab-pane name="messages" tab="消息管理">
          <div class="chat-toolbar">
            <n-input
              v-model:value="keyword"
              clearable
              placeholder="搜索消息内容或用户昵称"
              style="width: 260px"
              @keyup.enter="searchMessages"
            />
            <n-select
              v-model:value="msgStatus"
              :options="msgStatusOptions"
              style="width: 130px"
              @update:value="() => loadMessages(1)"
            />
            <n-button type="primary" @click="searchMessages">搜索</n-button>
            <n-button @click="resetMessageFilters">重置</n-button>
            <n-button :loading="msgLoading" @click="loadMessages(msgPage)">刷新</n-button>
            <span class="toolbar-tip">共 {{ msgTotal }} 条消息</span>
          </div>
          <n-data-table
            :columns="messageColumns"
            :data="msgList"
            :loading="msgLoading"
            :bordered="false"
            :row-key="(row) => row.id"
            size="small"
          />
          <div class="pagination-row">
            <n-pagination
              :page="msgPage"
              :page-size="MSG_PAGE_SIZE"
              :item-count="msgTotal"
              @update:page="loadMessages"
            />
          </div>
        </n-tab-pane>

        <n-tab-pane name="muted" :tab="`禁言名单（${mutedList.length}）`">
          <div class="chat-toolbar">
            <n-button :loading="mutedLoading" @click="loadMutedList">刷新禁言名单</n-button>
            <span class="toolbar-tip">
              禁言到期后自动恢复；管理员可随时解除禁言，解除后在线用户立即恢复发言
            </span>
          </div>
          <n-data-table
            :columns="mutedColumns"
            :data="mutedList"
            :loading="mutedLoading"
            :bordered="false"
            :row-key="(row) => row.user_id"
            size="small"
          />
        </n-tab-pane>
      </n-tabs>
    </n-card>

    <UserModerationModals ref="moderationRef" @changed="refreshAfterAction" />
  </div>
</template>

<style scoped>
.chat-manage-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.chat-stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}

.stat-card {
  background: #fff;
  border-radius: 10px;
}

.chat-main-card {
  background: #fff;
  border-radius: 10px;
}

.global-mute-card {
  background: #fff;
  border-radius: 10px;
}

.global-mute-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.global-mute-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #222;
  font-size: 15px;
  font-weight: 600;
}

.global-mute-desc {
  margin: 6px 0 0;
  color: #999;
  font-size: 13px;
  line-height: 1.6;
}

.chat-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.toolbar-tip {
  margin-left: auto;
  color: #999;
  font-size: 13px;
}

.pagination-row {
  display: flex;
  justify-content: flex-end;
  margin-top: 14px;
}
</style>
