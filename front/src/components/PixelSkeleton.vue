<script setup>
defineProps({
  variant: { type: String, default: "article" },
  count: { type: Number, default: 3 },
});
</script>

<template>
  <div
    class="px-skeleton"
    :class="`is-${variant}`"
    role="status"
    aria-live="polite"
    aria-label="内容加载中"
  >
    <template v-if="variant === 'article'">
      <div v-for="n in count" :key="n" class="px-sk-card">
        <span class="px-sk-bar is-title"></span>
        <div class="px-sk-meta">
          <span class="px-sk-bar"></span>
          <span class="px-sk-bar"></span>
          <span class="px-sk-bar"></span>
        </div>
        <div class="px-sk-tags">
          <span class="px-sk-chip"></span>
          <span class="px-sk-chip"></span>
        </div>
      </div>
    </template>

    <template v-else-if="variant === 'detail'">
      <div class="px-sk-card is-detail">
        <span class="px-sk-bar is-headline"></span>
        <div class="px-sk-meta">
          <span class="px-sk-bar"></span>
          <span class="px-sk-bar"></span>
          <span class="px-sk-bar"></span>
        </div>
        <div class="px-sk-lines">
          <span v-for="n in 6" :key="n" class="px-sk-bar" :class="{ 'is-short': n === 6 }"></span>
        </div>
        <div class="px-sk-tags">
          <span class="px-sk-chip"></span>
          <span class="px-sk-chip"></span>
        </div>
      </div>
    </template>

    <template v-else>
      <div v-for="n in count" :key="n" class="px-sk-row">
        <span class="px-sk-chip is-square"></span>
        <span class="px-sk-bar" :class="{ 'is-short': n % 3 === 0 }"></span>
      </div>
    </template>

    <span class="px-sk-sr">加载中…</span>
  </div>
</template>

<style scoped>
.px-skeleton {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.px-sk-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 22px 26px;
  border: 2px solid var(--pixel-line);
  border-radius: 8px;
  background: var(--card-bg);
  box-shadow: var(--pixel-shadow);
}

.px-sk-card.is-detail {
  gap: 18px;
  padding: 34px 38px;
}

.px-sk-row {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 15px 18px;
  border: 2px solid var(--pixel-line);
  border-radius: 6px;
  background: var(--card-bg);
  box-shadow: var(--pixel-shadow);
}

.px-sk-row .px-sk-bar {
  flex: 1;
  max-width: 72%;
}

.px-sk-bar,
.px-sk-chip {
  display: block;
  height: 12px;
  border-radius: 3px;
  background: linear-gradient(
    90deg,
    var(--skeleton-base) 25%,
    var(--skeleton-shine) 50%,
    var(--skeleton-base) 75%
  );
  background-size: 320% 100%;
  animation: px-sk-shimmer 1.7s steps(8) infinite;
}

.px-sk-bar.is-title {
  width: 62%;
  height: 22px;
}

.px-sk-bar.is-headline {
  width: 70%;
  height: 30px;
}

.px-sk-bar.is-short {
  width: 46%;
}

.px-sk-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.px-sk-meta .px-sk-bar {
  width: 68px;
  height: 10px;
}

.px-sk-tags {
  display: flex;
  gap: 8px;
}

.px-sk-chip {
  width: 56px;
  height: 18px;
}

.px-sk-chip.is-square {
  width: 30px;
  height: 30px;
  flex-shrink: 0;
  border: 2px solid var(--pixel-line);
  border-radius: 4px;
  box-shadow: 2px 2px 0 var(--pixel-shadow-soft);
}

.px-sk-lines {
  display: flex;
  flex-direction: column;
  gap: 13px;
}

.px-sk-lines .px-sk-bar {
  width: 100%;
  height: 13px;
}

.px-sk-lines .px-sk-bar.is-short {
  width: 58%;
}

.px-sk-sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

@keyframes px-sk-shimmer {
  from {
    background-position: 100% 0;
  }

  to {
    background-position: -100% 0;
  }
}

@media (max-width: 700px) {
  .px-sk-card {
    padding: 18px 16px;
  }

  .px-sk-card.is-detail {
    padding: 24px 18px;
  }

  .px-sk-row {
    padding: 13px 14px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .px-sk-bar,
  .px-sk-chip {
    animation: none;
  }
}
</style>
