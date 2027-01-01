<script setup lang="ts">
const LAYER_TOKENS = [
  '--z-sticky',
  '--z-dropdown',
  '--z-overlay',
  '--z-modal',
  '--z-modal-dropdown',
  '--z-tooltip',
]

const readToken = (name: string): string =>
  getComputedStyle(document.documentElement).getPropertyValue(name).trim()
</script>

<template>
  <section class="ui-kit-tokens">
    <h2 class="ui-kit-tokens__title">Слои</h2>
    <div class="ui-kit-tokens__layers">
      <div
        v-for="token in LAYER_TOKENS"
        :key="token"
        class="ui-kit-tokens__layer"
      >
        <span class="ui-kit-tokens__name">{{ token }}</span>
        <span class="ui-kit-tokens__value">{{ readToken(token) }}</span>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.ui-kit-tokens {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--app-border);
  border-radius: 10px;
  background: var(--app-surface);
}

.ui-kit-tokens__title {
  margin: 0;
  color: var(--app-text);
  font-size: 15px;
  font-weight: 600;
}

.ui-kit-tokens__layers {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 8px;
}

.ui-kit-tokens__layer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 8px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-bg-soft);
}

.ui-kit-tokens__name {
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 11px;
}

.ui-kit-tokens__value {
  color: var(--app-text);
  font-family: var(--app-font-mono);
  font-size: 11px;
}
</style>
