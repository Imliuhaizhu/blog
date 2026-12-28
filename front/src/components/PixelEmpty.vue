<script setup>
import PixelIcon from "./PixelIcon.vue";

defineProps({
  title: { type: String, default: "这里空空的" },
  desc: { type: String, default: "" },
  icon: { type: String, default: "cat" },
});
</script>

<template>
  <div class="pixel-empty" role="status">
    <div class="pixel-empty-scene" aria-hidden="true">
      <span class="pe-cloud pe-cloud-a"></span>
      <span class="pe-cloud pe-cloud-b"></span>
      <span class="pe-star pe-s1"></span>
      <span class="pe-star pe-s2"></span>
      <span class="pe-star pe-s3"></span>
      <span class="pe-mascot">
        <PixelIcon :name="icon" :size="58" />
      </span>
      <span class="pe-ground"></span>
    </div>
    <p class="pixel-empty-title">{{ title }}</p>
    <p v-if="desc" class="pixel-empty-desc">{{ desc }}</p>
    <slot />
  </div>
</template>

<style scoped>
.pixel-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 42px 16px 36px;
  text-align: center;
}

.pixel-empty-scene {
  position: relative;
  width: 196px;
  height: 126px;
  margin-bottom: 16px;
  overflow: hidden;
  border: 2px solid var(--pixel-line);
  border-radius: 8px;
  background: linear-gradient(180deg, var(--accent-soft) 0%, var(--card-bg) 74%);
  box-shadow: 4px 4px 0 var(--pixel-ink);
}

.pe-ground {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 22px;
  background: var(--accent-soft);
  border-top: 2px solid var(--pixel-line);
}

.pe-mascot {
  position: absolute;
  left: 50%;
  bottom: 14px;
  z-index: 1;
  display: grid;
  place-items: center;
  color: var(--accent-strong);
  transform: translateX(-50%);
  filter: drop-shadow(3px 3px 0 var(--pixel-ink));
  animation: pe-bob 2.4s steps(2) infinite;
}

.pe-cloud {
  position: absolute;
  height: 8px;
  background: #fff;
  opacity: 0.9;
  box-shadow:
    10px -6px 0 0 #fff,
    20px -2px 0 0 #fff,
    10px 4px 0 0 #fff,
    20px 4px 0 0 #fff;
}

.pe-cloud-a {
  top: 22px;
  left: 22px;
}

.pe-cloud-b {
  top: 42px;
  right: 34px;
  transform: scale(0.72);
  opacity: 0.7;
}

.pe-star {
  position: absolute;
  width: 4px;
  height: 4px;
  background: var(--star);
  box-shadow: 0 0 0 1px rgba(38, 24, 41, 0.12);
  animation: pe-twinkle 2.4s steps(2) infinite;
}

.pe-s1 {
  top: 18px;
  left: 118px;
}

.pe-s2 {
  top: 48px;
  left: 160px;
  animation-delay: 0.7s;
}

.pe-s3 {
  top: 64px;
  left: 28px;
  animation-delay: 1.3s;
  width: 3px;
  height: 3px;
}

.pixel-empty-title {
  margin: 0;
  color: var(--text);
  font-family: var(--font-display);
  font-size: 19px;
}

.pixel-empty-desc {
  margin: 8px 0 0;
  max-width: 36ch;
  color: var(--text-secondary);
  font-size: 13px;
  line-height: 1.7;
}

[data-theme="dark"] .pe-cloud {
  background: #4a3060;
  box-shadow:
    10px -6px 0 0 #4a3060,
    20px -2px 0 0 #4a3060,
    10px 4px 0 0 #4a3060,
    20px 4px 0 0 #4a3060;
}

@keyframes pe-bob {
  50% {
    transform: translateX(-50%) translateY(-4px);
  }
}

@keyframes pe-twinkle {
  50% {
    opacity: 0.25;
  }
}

@media (prefers-reduced-motion: reduce) {
  .pe-mascot,
  .pe-star {
    animation: none;
  }
}
</style>
