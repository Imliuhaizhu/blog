<script setup>
defineProps({
  identity: { type: String, default: "" },
});
</script>

<template>
  <span
    v-if="identity"
    class="identity-badge"
    :title="`身份标识：${identity}`"
  >
    {{ identity }}
  </span>
</template>

<style scoped>
.identity-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border: 1px solid var(--pixel-line, var(--border-strong));
  border-radius: 4px;
  background: var(--accent-soft);
  color: var(--accent-strong);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
  vertical-align: middle;
}
</style>
