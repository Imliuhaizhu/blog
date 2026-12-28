<script setup>
import { computed, h, onMounted, reactive, ref } from "vue";
import {
  NButton,
  NCard,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NPopconfirm,
  NSelect,
  NSpace,
  NSwitch,
  NTag,
  NTree,
  useMessage,
} from "naive-ui";
import {
  createRole,
  deleteRole,
  fetchPermissionTree,
  fetchRolePermissions,
  fetchRoles,
  saveRolePermissions,
  updateRole,
} from "../../api/rbac";

const message = useMessage();

const roles = ref([]);
const loading = ref(false);
const permissionTree = ref([]);
const deletingId = ref(0);

const createVisible = ref(false);
const creating = ref(false);
const createForm = reactive({ name: "", description: "", template_role_id: 0 });

const editVisible = ref(false);
const editing = ref(false);
const editForm = reactive({ id: 0, name: "", description: "" });

const permVisible = ref(false);
const permLoading = ref(false);
const permSaving = ref(false);
const permRole = ref(null);
const checkedKeys = ref([]);

const templateOptions = computed(() => [
  { label: "空白角色（从零勾选权限）", value: 0 },
  ...roles.value
    .filter((role) => role.is_system !== 1)
    .map((role) => ({ label: `复制权限自：${role.name}`, value: role.id })),
]);

const permissionTypeMap = computed(() => {
  const map = new Map();
  const walk = (nodes) => {
    for (const node of nodes || []) {
      map.set(node.id, node.type);
      walk(node.children);
    }
  };
  walk(permissionTree.value);
  return map;
});

const treeData = computed(() => {
  const disabled = permRole.value?.is_system === 1;
  const convert = (nodes) =>
    (nodes || []).map((node) => {
      const item = {
        key: String(node.id),
        label: node.name,
      };
      if (disabled) {
        item.disabled = true;
      }
      if (node.children && node.children.length) {
        item.children = convert(node.children);
      }
      return item;
    });
  return convert(permissionTree.value);
});

const columns = [
  {
    title: "角色",
    key: "role",
    minWidth: 260,
    render(row) {
      return h(NSpace, { vertical: true, size: 2 }, {
        default: () => [
          h(NSpace, { size: 6, align: "center" }, {
            default: () => [
              h("span", { class: "role-name" }, row.name),
              h(
                NTag,
                {
                  size: "small",
                  bordered: false,
                  type: row.is_system === 1 ? "default" : "info",
                },
                { default: () => (row.is_system === 1 ? "内置" : "自定义") }
              ),
            ],
          }),
          h("div", { class: "role-meta" }, `${row.code} · ${row.description}`),
        ],
      });
    },
  },
  {
    title: "用户数",
    key: "user_count",
    width: 80,
    align: "center",
  },
  {
    title: "权限数",
    key: "permission_count",
    width: 100,
    align: "center",
    render(row) {
      return row.is_system === 1
        ? `全部 ${row.permission_count} 项`
        : `${row.permission_count} 项`;
    },
  },
  {
    title: "状态",
    key: "status",
    width: 100,
    render(row) {
      return h(NSpace, { size: 8, align: "center" }, {
        default: () => [
          h(NSwitch, {
            size: "small",
            value: row.status === 1,
            disabled: row.is_system === 1,
            onUpdateValue: (value) => toggleStatus(row, value),
          }),
          h("span", { class: "page-hint" }, row.status === 1 ? "启用" : "停用"),
        ],
      });
    },
  },
  {
    title: "操作",
    key: "actions",
    width: 230,
    render(row) {
      const actions = [
        h(
          NButton,
          {
            size: "small",
            type: "primary",
            secondary: true,
            onClick: () => openPermissions(row),
          },
          { default: () => "配置权限" }
        ),
      ];
      if (row.is_system !== 1) {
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
            { onPositiveClick: () => removeRole(row) },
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
                `确定删除角色「${row.name}」吗？删除后无法恢复。`,
            }
          )
        );
      }
      return h(NSpace, { size: 8, align: "center", wrap: false }, {
        default: () => actions,
      });
    },
  },
];

async function loadRoles() {
  loading.value = true;
  try {
    const data = await fetchRoles();
    roles.value = data.list ?? [];
  } catch (err) {
    message.error(err.message);
    roles.value = [];
  } finally {
    loading.value = false;
  }
}

async function loadPermissionTree() {
  try {
    const data = await fetchPermissionTree();
    permissionTree.value = data.list ?? [];
  } catch (err) {
    message.error(err.message);
    permissionTree.value = [];
  }
}

function openCreate() {
  createForm.name = "";
  createForm.description = "";
  createForm.template_role_id = 0;
  createVisible.value = true;
}

async function submitCreate() {
  if (creating.value) {
    return;
  }
  const name = createForm.name.trim();
  if (!name) {
    message.warning("请输入角色名称");
    return;
  }
  creating.value = true;
  try {
    const data = await createRole({
      name,
      description: createForm.description.trim(),
      template_role_id: createForm.template_role_id || 0,
    });
    message.success("新建角色成功，请配置权限");
    createVisible.value = false;
    await loadRoles();
    if (data?.role) {
      await openPermissions(data.role);
    }
  } catch (err) {
    message.error(err.message);
  } finally {
    creating.value = false;
  }
}

function openEdit(row) {
  editForm.id = row.id;
  editForm.name = row.name;
  editForm.description = row.description;
  editVisible.value = true;
}

async function submitEdit() {
  if (editing.value) {
    return;
  }
  const name = editForm.name.trim();
  if (!name) {
    message.warning("请输入角色名称");
    return;
  }
  editing.value = true;
  try {
    await updateRole({
      id: editForm.id,
      name,
      description: editForm.description.trim(),
    });
    message.success("修改角色成功");
    editVisible.value = false;
    await loadRoles();
  } catch (err) {
    message.error(err.message);
  } finally {
    editing.value = false;
  }
}

async function toggleStatus(row, enabled) {
  try {
    await updateRole({
      id: row.id,
      name: row.name,
      description: row.description,
      status: enabled ? 1 : 0,
    });
    message.success(enabled ? "已启用角色" : "已停用角色，相关用户权限立即失效");
    await loadRoles();
  } catch (err) {
    message.error(err.message);
  }
}

async function removeRole(row) {
  if (deletingId.value) {
    return;
  }
  deletingId.value = row.id;
  try {
    await deleteRole(row.id);
    message.success("删除角色成功");
    await loadRoles();
  } catch (err) {
    message.error(err.message);
  } finally {
    deletingId.value = 0;
  }
}

async function openPermissions(row) {
  permRole.value = row;
  checkedKeys.value = [];
  permVisible.value = true;
  permLoading.value = true;
  await loadPermissionTree();
  try {
    const data = await fetchRolePermissions(row.id);
    checkedKeys.value = (data.permission_ids || []).map((id) => String(id));
  } catch (err) {
    message.error(err.message);
  } finally {
    permLoading.value = false;
  }
}

async function submitPermissions() {
  if (permSaving.value || !permRole.value) {
    return;
  }
  if (permRole.value.is_system === 1) {
    message.warning("内置角色权限不可修改");
    return;
  }
  const ids = checkedKeys.value
    .map((key) => Number(key))
    .filter((id) => permissionTypeMap.value.get(id) !== 1);
  permSaving.value = true;
  try {
    await saveRolePermissions({
      role_id: permRole.value.id,
      permission_ids: ids,
    });
    message.success("保存权限成功，立即生效");
    permVisible.value = false;
    await loadRoles();
  } catch (err) {
    message.error(err.message);
  } finally {
    permSaving.value = false;
  }
}

onMounted(async () => {
  await Promise.all([loadRoles(), loadPermissionTree()]);
});
</script>

<template>
  <n-card title="角色权限">
    <template #header-extra>
      <n-button type="primary" @click="openCreate">
        新建自定义角色
      </n-button>
    </template>

    <p class="page-tip">
      除内置 admin 外，角色均可自定义创建、改名、配置权限和停用；目录节点只用于分组，不写入授权。
    </p>

    <n-data-table
      size="small"
      :columns="columns"
      :data="roles"
      :loading="loading"
      :row-key="(row) => row.id"
      :single-line="false"
      :scroll-x="860"
    />

    <n-modal
      v-model:show="createVisible"
      preset="card"
      title="新建自定义角色"
      style="width: 460px"
      :mask-closable="false"
    >
      <n-form label-placement="top" :show-feedback="false">
        <n-form-item label="角色名称">
          <n-input
            v-model:value="createForm.name"
            placeholder="例如：评论审核员"
            :maxlength="64"
            show-count
          />
        </n-form-item>
        <n-form-item label="角色说明" style="margin-top: 14px">
          <n-input
            v-model:value="createForm.description"
            placeholder="这个角色负责什么"
            :maxlength="255"
          />
        </n-form-item>
        <n-form-item label="初始权限模板" style="margin-top: 14px">
          <n-select
            v-model:value="createForm.template_role_id"
            :options="templateOptions"
          />
        </n-form-item>
      </n-form>
      <p class="page-tip">
        角色编码由系统自动生成（custom_N），仅作唯一标识和日志展示，不参与鉴权分支。
      </p>
      <template #footer>
        <n-space justify="end">
          <n-button @click="createVisible = false">取消</n-button>
          <n-button type="primary" :loading="creating" @click="submitCreate">
            创建并配置权限
          </n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal
      v-model:show="editVisible"
      preset="card"
      title="编辑角色"
      style="width: 440px"
      :mask-closable="false"
    >
      <n-form label-placement="top" :show-feedback="false">
        <n-form-item label="角色名称">
          <n-input
            v-model:value="editForm.name"
            placeholder="角色名称"
            :maxlength="64"
            show-count
          />
        </n-form-item>
        <n-form-item label="角色说明" style="margin-top: 14px">
          <n-input
            v-model:value="editForm.description"
            placeholder="角色说明"
            :maxlength="255"
          />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="editVisible = false">取消</n-button>
          <n-button type="primary" :loading="editing" @click="submitEdit">
            保存修改
          </n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal
      v-model:show="permVisible"
      preset="card"
      :title="permRole ? `配置权限 · ${permRole.name}` : '配置权限'"
      style="width: 680px"
      :mask-closable="false"
    >
      <n-space vertical :size="12">
        <p class="page-tip" style="margin: 0">
          目录只做分组不参与授权；勾选操作时后端会自动补齐所属菜单。内置超级管理员直接放行全部接口，其权限不可修改。
        </p>
        <div class="perm-tree-box">
          <n-tree
            block-line
            checkable
            default-expand-all
            cascade
            :data="treeData"
            :checked-keys="checkedKeys"
            :selectable="false"
            @update:checked-keys="(keys) => (checkedKeys = keys)"
          />
        </div>
      </n-space>
      <template #footer>
        <n-space justify="end">
          <n-button @click="permVisible = false">关闭</n-button>
          <n-button
            v-if="permRole && permRole.is_system !== 1"
            type="primary"
            :loading="permSaving"
            @click="submitPermissions"
          >
            保存权限
          </n-button>
        </n-space>
      </template>
    </n-modal>
  </n-card>
</template>

<style scoped>
.page-tip {
  margin: 0 0 16px;
  color: #a185a2;
  font-size: 12px;
}

.page-hint {
  color: #a185a2;
  font-size: 12px;
}

.role-name {
  font-weight: 600;
}

.role-meta {
  color: #8a7388;
  font-size: 12px;
}

.perm-tree-box {
  max-height: 420px;
  overflow: auto;
  padding: 8px 4px;
  border: 1px solid #f0c9dc;
  border-radius: 6px;
}
</style>
