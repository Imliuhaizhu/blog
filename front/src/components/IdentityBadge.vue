<script setup>
import { computed } from "vue";

const props = defineProps({
  identities: { type: Array, default: () => [] },
});

const items = computed(() =>
  (Array.isArray(props.identities) ? props.identities : [])
    .map((item) => String(item ?? "").trim())
    .filter(Boolean)
    .slice(0, 3)
);
</script>

<template>
  <span v-if="items.length" class="identity-badges">
    <span
      v-for="(item, idx) in items"
      :key="`${item}-${idx}`"
      class="identity-badge"
      :title="`身份标识：${item}`"
    >
      {{ item }}
    </span>
  </span>
</template>

<style scoped>
.identity-badges {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  vertical-align: middle;
}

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
}
</style>
