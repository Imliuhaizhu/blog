<script setup>
import { reactive } from "vue";
import {
  NButton,
  NInput,
  NInputNumber,
  NModal,
  NPopconfirm,
  NRadio,
  NRadioGroup,
  NSpace,
  NTag,
  useMessage,
} from "naive-ui";
import {
  banChatUser,
  deleteAdminChatMessage,
  fetchAdminChatMessages,
  fetchAdminChatUserComments,
  handleAdminChatReport,
  muteChatUser,
} from "../api/chat";
import { siteConfig } from "../utils/siteConfig";

const emit = defineEmits(["changed"]);
const message = useMessage();
const FRONT_URL = (import.meta.env.VITE_FRONT_URL || "").replace(/\/+$/, "");

const muteModal = reactive({
  visible: false,
  userId: 0,
  username: "",
  minutes: 60,
  reportId: null,
  submitting: false,
});
const banModal = reactive({
  visible: false,
  userId: 0,
  username: "",
  mode: "temporary",
  hours: 24,
  reason: "",
  submitting: false,
});
const userMsgModal = reactive({
  visible: false,
  userId: 0,
  username: "",
  loading: false,
  list: [],
  total: 0,
});
const userCommentsModal = reactive({
  visible: false,
  userId: 0,
  username: "",
  loading: false,
  list: [],
  total: 0,
});

function formatDate(value) {
  if (!value) {
    return "-";
  }
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function commentStatusInfo(status) {
  const map = {
    0: { text: "待审", type: "warning" },
    1: { text: "已发布", type: "success" },
    2: { text: "已驳回", type: "error" },
  };
  return map[status] || map[0];
}

function openMute({ userId, username, reportId = null }) {
  if (!userId || userId <= 0) {
    message.warning("无法识别该用户");
    return;
  }
  muteModal.userId = userId;
  muteModal.username = username || "";
  muteModal.reportId = reportId;
  muteModal.minutes = 60;
  muteModal.submitting = false;
  muteModal.visible = true;
}

function openBan({ userId, username }) {
  if (!userId || userId <= 0) {
    message.warning("无法识别该用户");
    return;
  }
  banModal.userId = userId;
  banModal.username = username || "";
  banModal.mode = "temporary";
  banModal.hours = 24;
  banModal.reason = "";
  banModal.submitting = false;
  banModal.visible = true;
}

async function loadUserMessages() {
  if (!userMsgModal.userId) {
    return;
  }
  userMsgModal.loading = true;
  try {
    const data = await fetchAdminChatMessages({
      page: 1,
      pageSize: 50,
      userId: userMsgModal.userId,
    });
    userMsgModal.list = data.list ?? [];
    userMsgModal.total = data.total ?? 0;
  } catch (err) {
    message.error(err.message || "加载用户发言失败");
    userMsgModal.list = [];
    userMsgModal.total = 0;
  } finally {
    userMsgModal.loading = false;
  }
}

function openMessages({ userId, username }) {
  if (!userId || userId <= 0) {
    message.warning("无法识别该用户");
    return;
  }
  userMsgModal.userId = userId;
  userMsgModal.username = username || "";
  userMsgModal.list = [];
  userMsgModal.total = 0;
  userMsgModal.visible = true;
  loadUserMessages();
}

async function loadUserComments() {
  if (!userCommentsModal.userId) {
    return;
  }
  userCommentsModal.loading = true;
  try {
    const data = await fetchAdminChatUserComments(userCommentsModal.userId, 30);
    userCommentsModal.list = data.list ?? [];
    userCommentsModal.total = data.total ?? 0;
  } catch (err) {
    message.error(err.message || "加载用户评论失败");
    userCommentsModal.list = [];
    userCommentsModal.total = 0;
  } finally {
    userCommentsModal.loading = false;
  }
}

function openComments({ userId, username }) {
  if (!userId || userId <= 0) {
    message.warning("无法识别该用户");
    return;
  }
  userCommentsModal.userId = userId;
  userCommentsModal.username = username || "";
  userCommentsModal.list = [];
  userCommentsModal.total = 0;
  userCommentsModal.visible = true;
  loadUserComments();
}

async function deleteMessageInModal(row) {
  try {
    await deleteAdminChatMessage(row.id);
    message.success("消息已删除");
    await loadUserMessages();
    emit("changed");
  } catch (err) {
    message.error(err.message || "删除失败");
  }
}

function banFromUserModal() {
  const userId = userMsgModal.userId;
  const username = userMsgModal.username;
  userMsgModal.visible = false;
  openBan({ userId, username });
}

async function submitMute() {
  if (muteModal.submitting) {
    return;
  }
  const minutes = Number(muteModal.minutes);
  if (
    !Number.isInteger(minutes) ||
    minutes < 1 ||
    minutes > siteConfig.chat_max_mute_minutes
  ) {
    message.warning(`禁言时长需在 1~${siteConfig.chat_max_mute_minutes} 分钟之间`);
    return;
  }
  muteModal.submitting = true;
  try {
    if (muteModal.reportId) {
      await handleAdminChatReport(muteModal.reportId, {
        action: "mute",
        minutes,
      });
    } else {
      await muteChatUser(muteModal.userId, minutes);
    }
    message.success(`已禁言用户 ${muteModal.username} ${minutes} 分钟`);
    muteModal.visible = false;
    emit("changed");
  } catch (err) {
    message.error(err.message || "禁言失败");
  } finally {
    muteModal.submitting = false;
  }
}

async function submitBan() {
  if (banModal.submitting) {
    return;
  }
  const permanent = banModal.mode === "permanent";
  const hours = Number(banModal.hours);
  if (
    !permanent &&
    (!Number.isInteger(hours) || hours < 1 || hours > siteConfig.chat_max_ban_hours)
  ) {
    message.warning(`限时封禁时长需在 1~${siteConfig.chat_max_ban_hours} 小时之间`);
    return;
  }
  const reason = banModal.reason.trim();
  if (Array.from(reason).length > siteConfig.chat_ban_reason_max_length) {
    message.warning(`封禁原因不能超过 ${siteConfig.chat_ban_reason_max_length} 字`);
    return;
  }
  banModal.submitting = true;
  try {
    await banChatUser(banModal.userId, {
      hours: permanent ? undefined : hours,
      permanent,
      reason,
    });
    message.success(
      permanent
        ? `已永久封禁用户 ${banModal.username}`
        : `已封禁用户 ${banModal.username} ${hours} 小时`
    );
    banModal.visible = false;
    emit("changed");
  } catch (err) {
    message.error(err.message || "封禁失败");
  } finally {
    banModal.submitting = false;
  }
}

defineExpose({ openMute, openBan, openMessages, openComments });
</script>

<template>
  <n-modal
    v-model:show="userMsgModal.visible"
    preset="card"
    :title="`发言记录 - ${userMsgModal.username}（ID：${userMsgModal.userId}）`"
    style="width: 720px; max-width: calc(100vw - 32px)"
  >
    <div v-if="userMsgModal.loading" class="modal-empty">加载中…</div>
    <div v-else-if="userMsgModal.list.length === 0" class="modal-empty">
      该用户暂无发言记录
    </div>
    <div v-else class="user-msg-list">
      <div v-for="item in userMsgModal.list" :key="item.id" class="user-msg-item">
        <div class="user-msg-meta">
          <span>#{{ item.id }}</span>
          <n-tag
            size="tiny"
            :type="item.status === 1 ? 'success' : 'error'"
            :bordered="false"
          >
            {{ item.status === 1 ? "正常" : "已删除" }}
          </n-tag>
          <span>{{ formatDate(item.created_at) }}</span>
          <n-popconfirm
            v-if="item.status === 1"
            @positive-click="() => deleteMessageInModal(item)"
          >
            <template #trigger>
              <n-button text type="error" size="tiny">删除</n-button>
            </template>
            确定删除这条消息吗？
          </n-popconfirm>
        </div>
        <div class="user-msg-content">{{ item.content }}</div>
      </div>
    </div>
    <template #footer>
      <n-space justify="end">
        <n-button @click="userMsgModal.visible = false">关闭</n-button>
        <n-button type="error" @click="banFromUserModal">封禁该用户</n-button>
      </n-space>
    </template>
  </n-modal>

  <n-modal
    v-model:show="userCommentsModal.visible"
    preset="card"
    :title="`评论记录 - ${userCommentsModal.username}（ID：${userCommentsModal.userId}）`"
    style="width: 760px; max-width: calc(100vw - 32px)"
  >
    <div v-if="userCommentsModal.loading" class="modal-empty">加载中…</div>
    <div v-else-if="userCommentsModal.list.length === 0" class="modal-empty">
      该用户暂无评论记录
    </div>
    <div v-else class="user-msg-list">
      <div v-for="item in userCommentsModal.list" :key="item.id" class="user-msg-item">
        <div class="user-msg-meta">
          <span>#{{ item.id }}</span>
          <n-tag
            size="tiny"
            :type="commentStatusInfo(item.status).type"
            :bordered="false"
          >
            {{ commentStatusInfo(item.status).text }}
          </n-tag>
          <a
            class="user-comment-article"
            :href="`${FRONT_URL}/article/${item.article_id}`"
            target="_blank"
            rel="noopener"
          >
            {{ item.article_title || `文章 #${item.article_id}` }}
          </a>
          <span>{{ formatDate(item.created_at) }}</span>
        </div>
        <div class="user-msg-content">{{ item.content }}</div>
        <div v-if="item.ai_reason" class="user-comment-reason">
          AI 审阅说明：{{ item.ai_reason }}
        </div>
      </div>
    </div>
    <template #footer>
      <n-space justify="end">
        <n-button @click="userCommentsModal.visible = false">关闭</n-button>
      </n-space>
    </template>
  </n-modal>

  <n-modal
    v-model:show="muteModal.visible"
    preset="card"
    title="禁言用户"
    style="width: 420px; max-width: calc(100vw - 32px)"
  >
    <p class="modal-tip">
      用户：{{ muteModal.username }}（ID：{{ muteModal.userId }}）
    </p>
    <p v-if="muteModal.reportId" class="modal-tip">
      确认后将对该用户禁言，并把举报工单标记为已处置。
    </p>
    <div class="modal-field">
      <span>禁言时长（分钟，1~{{ siteConfig.chat_max_mute_minutes }}）</span>
      <n-input-number
        v-model:value="muteModal.minutes"
        :min="1"
        :max="siteConfig.chat_max_mute_minutes"
        style="width: 100%"
      />
    </div>
    <template #footer>
      <n-space justify="end">
        <n-button @click="muteModal.visible = false">取消</n-button>
        <n-button
          type="warning"
          :loading="muteModal.submitting"
          @click="submitMute"
        >
          确认禁言
        </n-button>
      </n-space>
    </template>
  </n-modal>

  <n-modal
    v-model:show="banModal.visible"
    preset="card"
    title="封禁用户"
    style="width: 460px; max-width: calc(100vw - 32px)"
  >
    <p class="modal-tip">
      用户：{{ banModal.username }}（ID：{{ banModal.userId }}）
    </p>
    <p class="modal-tip">
      封禁会令该用户旧登录令牌立即失效并踢下线；封禁期间无法进入聊天室，也不能评论文章、点赞、修改资料等互动操作，同时记入黑名单。
    </p>
    <div class="modal-field">
      <span>封禁类型</span>
      <n-radio-group v-model:value="banModal.mode" class="ban-mode-group">
        <n-radio value="temporary">限时封禁</n-radio>
        <n-radio value="permanent">永久封禁</n-radio>
      </n-radio-group>
    </div>
    <div v-if="banModal.mode === 'temporary'" class="modal-field">
      <span>封禁时长（小时，1~{{ siteConfig.chat_max_ban_hours }}）</span>
      <n-input-number
        v-model:value="banModal.hours"
        :min="1"
        :max="siteConfig.chat_max_ban_hours"
        style="width: 100%"
      />
    </div>
    <p v-else class="modal-warn">
      永久封禁后该用户将无法登录聊天室，也不能评论文章、点赞或修改资料，只能在黑名单中由管理员手动解除。
    </p>
    <div class="modal-field">
      <span>
        封禁原因（选填，最多 {{ siteConfig.chat_ban_reason_max_length }} 字）
      </span>
      <n-input
        v-model:value="banModal.reason"
        type="textarea"
        :maxlength="siteConfig.chat_ban_reason_max_length"
        show-count
        :autosize="{ minRows: 2, maxRows: 4 }"
        placeholder="例如：多次发布违规广告、辱骂他人等"
      />
    </div>
    <template #footer>
      <n-space justify="end">
        <n-button @click="banModal.visible = false">取消</n-button>
        <n-button
          type="error"
          :loading="banModal.submitting"
          @click="submitBan"
        >
          {{ banModal.mode === "permanent" ? "确认永久封禁" : "确认封禁" }}
        </n-button>
      </n-space>
    </template>
  </n-modal>
</template>

<style scoped>
.modal-tip {
  margin: 0 0 12px;
  color: #555;
  font-size: 14px;
  line-height: 1.7;
}

.modal-field span {
  display: block;
  margin-bottom: 6px;
  color: #666;
  font-size: 13px;
}

.ban-mode-group {
  display: flex;
  gap: 16px;
}

.modal-warn {
  margin: 0 0 12px;
  padding: 8px 10px;
  border-radius: 6px;
  background: #fff0f4;
  color: #d9436b;
  font-size: 13px;
  line-height: 1.6;
}

.modal-empty {
  padding: 28px 0;
  color: #999;
  font-size: 14px;
  text-align: center;
}

.user-msg-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 420px;
  overflow-y: auto;
}

.user-msg-item {
  padding: 10px 12px;
  border: 1px solid #eee;
  border-radius: 8px;
  background: #fff7fb;
}

.user-msg-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 6px;
  color: #999;
  font-size: 12px;
}

.user-msg-content {
  color: #333;
  font-size: 14px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.user-comment-article {
  max-width: 240px;
  overflow: hidden;
  color: #dd4a86;
  text-overflow: ellipsis;
  text-decoration: none;
  white-space: nowrap;
}

.user-comment-article:hover {
  text-decoration: underline;
}

.user-comment-reason {
  margin-top: 6px;
  color: #999;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}
</style>
