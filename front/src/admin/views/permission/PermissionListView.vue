<script setup>
import { computed, h, onMounted, reactive, ref } from "vue";
import {
  NButton,
  NCard,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NPopconfirm,
  NSelect,
  NSpace,
  NSwitch,
  NTag,
  useMessage,
} from "naive-ui";
import {
  createPermission,
  deletePermission,
  fetchPermissionList,
  updatePermission,
} from "../../api/permission";

const message = useMessage();

const TYPE_META = {
  1: { label: "目录", tagType: "default" },
  2: { label: "菜单", tagType: "info" },
  3: { label: "操作", tagType: "success" },
};

const typeOptions = [
  { label: "目录（顶层分组）", value: 1 },
  { label: "菜单（后台页面入口）", value: 2 },
  { label: "操作（按钮 / 接口权限）", value: 3 },
];

const tree = ref([]);
const expandedRowKeys = ref([]);
const loading = ref(false);
const togglingId = ref(0);
const deletingId = ref(0);

const formVisible = ref(false);
const saving = ref(false);
const form = reactive({
  id: 0,
  isEdit: false,
  type: 3,
  parent_id: 0,
  code: "",
  name: "",
  path: "",
  sort: 0,
  status: 1,
  description: "",
});

const flatNodes = computed(() => {
  const list = [];
  const walk = (nodes) => {
    for (const node of nodes || []) {
      list.push(node);
      walk(node.children);
    }
  };
  walk(tree.value);
  return list;
});

const parentOptions = computed(() => {
  const parentType = form.type === 2 ? 1 : form.type === 3 ? 2 : 0;
  if (!parentType) {
    return [];
  }
  return flatNodes.value
    .filter((node) => node.type === parentType)
    .map((node) => ({
      label: node.status === 1 ? node.name : `${node.name}（已停用）`,
      value: node.id,
    }));
});

const columns = computed(() => [
  {
    title: "权限节点",
    key: "name",
    minWidth: 220,
    render(row) {
      const meta = TYPE_META[row.type] || { label: "未知", tagType: "default" };
      return h(
        NSpace,
        { size: 6, align: "center", wrap: false },
        {
          default: () => [
            h("span", { class: "perm-name" }, row.name),
            h(
              NTag,
              { size: "small", bordered: false, type: meta.tagType },
              { default: () => meta.label }
            ),
          ],
        }
      );
    },
  },
  {
    title: "权限标识",
    key: "code",
    minWidth: 180,
    render(row) {
      return h("code", { class: "perm-code" }, row.code);
    },
  },
  {
    title: "前端路由",
    key: "path",
    minWidth: 160,
    render(row) {
      return row.path || "—";
    },
  },
  {
    title: "排序",
    key: "sort",
    width: 70,
    align: "center",
  },
  {
    title: "状态",
    key: "status",
    width: 100,
    render(row) {
      return h(
        NSpace,
        { size: 8, align: "center" },
        {
          default: () => [
            h(NSwitch, {
              size: "small",
              value: row.status === 1,
              loading: togglingId.value === row.id,
              onUpdateValue: (value) => toggleStatus(row, value),
            }),
            h("span", { class: "page-hint" }, row.status === 1 ? "启用" : "停用"),
          ],
        }
      );
    },
  },
  {
    title: "操作",
    key: "actions",
    width: 230,
    render(row) {
      const actions = [];
      if (row.type === 1) {
        actions.push(
          h(
            NButton,
            {
              size: "small",
              text: true,
              type: "primary",
              onClick: () => openCreateChild(row),
            },
            { default: () => "新增菜单" }
          )
        );
      } else if (row.type === 2) {
        actions.push(
          h(
            NButton,
            {
              size: "small",
              text: true,
              type: "primary",
              onClick: () => openCreateChild(row),
            },
            { default: () => "新增操作" }
          )
        );
      }
      actions.push(
        h(
          NButton,
          {
            size: "small",
            text: true,
            type: "primary",
            onClick: () => openEdit(row),
          },
          { default: () => "编辑" }
        )
      );
      actions.push(
        h(
          NPopconfirm,
          { onPositiveClick: () => removeNode(row) },
          {
            trigger: () =>
              h(
                NButton,
                {
                  size: "small",
                  text: true,
                  type: "error",
                  loading: deletingId.value === row.id,
                },
                { default: () => "删除" }
              ),
            default: () =>
              `确定删除节点「${row.name}」吗？已授权该节点的角色会同步失去该权限。`,
          }
        )
      );
      return h(
        NSpace,
        { size: 8, align: "center", wrap: false },
        { default: () => actions }
      );
    },
  },
]);

function collectExpandableKeys(nodes) {
  const keys = [];
  const walk = (list) => {
    for (const node of list || []) {
      if (node.children && node.children.length) {
        keys.push(node.id);
        walk(node.children);
      }
    }
  };
  walk(nodes);
  return keys;
}

async function loadTree() {
  loading.value = true;
  try {
    const data = await fetchPermissionList();
    tree.value = data.list ?? [];
    expandedRowKeys.value = collectExpandableKeys(tree.value);
  } catch (err) {
    message.error(err.message);
    tree.value = [];
    expandedRowKeys.value = [];
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  form.id = 0;
  form.isEdit = false;
  form.type = 3;
  form.parent_id = 0;
  form.code = "";
  form.name = "";
  form.path = "";
  form.sort = 0;
  form.status = 1;
  form.description = "";
}

function openCreateDir() {
  resetForm();
  form.type = 1;
  formVisible.value = true;
}

function openCreateChild(node) {
  if (node.type !== 1 && node.type !== 2) {
    return;
  }
  resetForm();
  form.type = node.type === 1 ? 2 : 3;
  form.parent_id = node.id;
  formVisible.value = true;
}

function onTypeChange(value) {
  form.type = value;
  form.parent_id = 0;
  if (value !== 2) {
    form.path = "";
  }
}

function openEdit(node) {
  form.id = node.id;
  form.isEdit = true;
  form.type = node.type;
  form.parent_id = node.parent_id || 0;
  form.code = node.code || "";
  form.name = node.name || "";
  form.path = node.path || "";
  form.sort = node.sort ?? 0;
  form.status = node.status;
  form.description = node.description || "";
  formVisible.value = true;
}

async function submitForm() {
  if (saving.value) {
    return;
  }
  const code = form.code.trim();
  const name = form.name.trim();
  if (!name) {
    message.warning("请输入权限名称");
    return;
  }
  if (!code) {
    message.warning("请输入权限标识");
    return;
  }
  if (form.type !== 1 && !(Number(form.parent_id) > 0)) {
    message.warning(form.type === 2 ? "请选择所属目录" : "请选择所属菜单");
    return;
  }
  if (form.type === 2 && !form.path.trim()) {
    message.warning("请输入前端路由路径");
    return;
  }
  const payload = {
    parent_id: form.type === 1 ? 0 : Number(form.parent_id),
    code,
    name,
    type: form.type,
    path: form.type === 2 ? form.path.trim() : "",
    sort: Number(form.sort) || 0,
    status: form.status,
    description: form.description.trim(),
  };
  saving.value = true;
  try {
    if (form.isEdit) {
      await updatePermission({ id: form.id, ...payload });
      message.success("修改权限节点成功");
    } else {
      await createPermission(payload);
      message.success("新建权限节点成功");
    }
    formVisible.value = false;
    await loadTree();
  } catch (err) {
    message.error(err.message);
  } finally {
    saving.value = false;
  }
}

async function toggleStatus(node, enabled) {
  if (togglingId.value) {
    return;
  }
  togglingId.value = node.id;
  try {
    await updatePermission({
      id: node.id,
      parent_id: node.parent_id,
      code: node.code,
      name: node.name,
      path: node.path || "",
      sort: node.sort,
      status: enabled ? 1 : 0,
      description: node.description || "",
    });
    message.success(
      enabled ? "已启用该权限节点" : "已停用该权限节点，下级节点已同步停用"
    );
    await loadTree();
  } catch (err) {
    message.error(err.message);
  } finally {
    togglingId.value = 0;
  }
}

async function removeNode(node) {
  if (deletingId.value) {
    return;
  }
  deletingId.value = node.id;
  try {
    await deletePermission(node.id);
    message.success("删除权限节点成功");
    await loadTree();
  } catch (err) {
    message.error(err.message);
  } finally {
    deletingId.value = 0;
  }
}

onMounted(loadTree);
</script>

<template>
  <n-card title="权限节点">
    <template #header-extra>
      <n-button type="primary" @click="openCreateDir">新增目录</n-button>
    </template>

    <p class="page-tip">
      权限节点按目录 → 菜单 → 操作三层维护，节点标识需与后端接口鉴权权限码保持一致；停用节点会同步停用下级节点，删除后不可恢复。
    </p>

    <n-data-table
      size="small"
      :columns="columns"
      :data="tree"
      :loading="loading"
      :row-key="(row) => row.id"
      :expanded-row-keys="expandedRowKeys"
      :single-line="false"
      :scroll-x="1020"
      @update:expanded-row-keys="(keys) => (expandedRowKeys = keys)"
    />

    <n-modal
      v-model:show="formVisible"
      preset="card"
      :title="form.isEdit ? '编辑权限节点' : '新建权限节点'"
      style="width: 520px"
      :mask-closable="false"
    >
      <n-form label-placement="top" :show-feedback="false">
        <n-form-item label="节点类型">
          <n-select
            v-if="!form.isEdit"
            :value="form.type"
            :options="typeOptions"
            @update:value="onTypeChange"
          />
          <n-tag
            v-else
            :type="(TYPE_META[form.type] && TYPE_META[form.type].tagType) || 'default'"
            :bordered="false"
          >
            {{ (TYPE_META[form.type] && TYPE_META[form.type].label) || "未知" }}
          </n-tag>
        </n-form-item>
        <n-form-item
          v-if="form.type !== 1"
          :label="form.type === 2 ? '所属目录' : '所属菜单'"
          style="margin-top: 14px"
        >
          <n-select
            v-model:value="form.parent_id"
            :options="parentOptions"
            :placeholder="form.type === 2 ? '请选择所属目录' : '请选择所属菜单'"
          />
        </n-form-item>
        <n-form-item label="权限名称" style="margin-top: 14px">
          <n-input
            v-model:value="form.name"
            placeholder="例如：管理背景音乐"
            :maxlength="64"
            show-count
          />
        </n-form-item>
        <n-form-item label="权限标识" style="margin-top: 14px">
          <n-input
            v-model:value="form.code"
            placeholder="例如：music:manage"
            :maxlength="64"
            show-count
          />
        </n-form-item>
        <n-form-item
          v-if="form.type === 2"
          label="前端路由路径"
          style="margin-top: 14px"
        >
          <n-input
            v-model:value="form.path"
            placeholder="例如：/admin/music"
            :maxlength="128"
          />
        </n-form-item>
        <n-form-item label="排序值" style="margin-top: 14px">
          <n-input-number
            v-model:value="form.sort"
            style="width: 100%"
            :precision="0"
          />
        </n-form-item>
        <n-form-item label="状态" style="margin-top: 14px">
          <n-space align="center" :size="10">
            <n-switch
              v-model:value="form.status"
              :checked-value="1"
              :unchecked-value="0"
            />
            <span class="page-hint">
              {{ form.status === 1 ? "启用" : "停用（下级节点会同步停用）" }}
            </span>
          </n-space>
        </n-form-item>
        <n-form-item label="权限说明" style="margin-top: 14px">
          <n-input
            v-model:value="form.description"
            type="textarea"
            :rows="2"
            placeholder="这个权限节点控制什么功能"
            :maxlength="255"
            show-count
          />
        </n-form-item>
      </n-form>
      <p class="page-tip" style="margin: 12px 0 0">
        权限标识用于代码里的接口鉴权（RequirePermission），修改标识后需确保代码中的权限码同步更新。
      </p>
      <template #footer>
        <n-space justify="end">
          <n-button @click="formVisible = false">取消</n-button>
          <n-button type="primary" :loading="saving" @click="submitForm">
            保存
          </n-button>
        </n-space>
      </template>
    </n-modal>
  </n-card>
</template>

<style scoped>
.page-tip {
  margin: 0 0 14px;
  color: #a185a2;
  font-size: 12px;
}

.page-hint {
  color: #a185a2;
  font-size: 12px;
}

.perm-name {
  font-weight: 600;
}

.perm-code {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 4px;
  background: #fff0f7;
  color: #6f5573;
  font-size: 12px;
}
</style>
