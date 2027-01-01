<script setup lang="ts">
import { provide, ref } from 'vue'
import { UI_KIT_THEME } from '../model/themeKey'
import { useUiKitTheme } from '../model/useUiKitTheme'
import UiKitControlsDemo from './UiKitControlsDemo.vue'
import UiKitFormsDemo from './UiKitFormsDemo.vue'
import UiKitOverlaysDemo from './UiKitOverlaysDemo.vue'
import UiKitThemePanel from './UiKitThemePanel.vue'
import UiKitTokens from './UiKitTokens.vue'

type GroupKey = 'controls' | 'forms' | 'overlays' | 'tokens'

const GROUPS: readonly { key: GroupKey; label: string; count: number }[] = [
  { key: 'controls', label: 'Контролы', count: 5 },
  { key: 'forms', label: 'Ввод', count: 8 },
  { key: 'overlays', label: 'Оверлеи', count: 4 },
  { key: 'tokens', label: 'Слои', count: 0 },
]

const active = ref<GroupKey>('controls')

const theme = useUiKitTheme()
provide(UI_KIT_THEME, theme)

const { tokens, setToken, resetToken, resetAll, changedCount, css } = theme
</script>

<template>
  <div class="ui-kit-page">
    <header class="ui-kit-page__head">
      <h1 class="ui-kit-page__title">UI Kit — терминальный набор</h1>
      <p class="ui-kit-page__subtitle">
        17 примитивов из <code>@/shared/ui/terminal</code>. У каждого — живое превью, вкладки props и стили, готовый сниппет.
      </p>
    </header>

    <nav class="ui-kit-page__nav">
      <button
        v-for="group in GROUPS"
        :key="group.key"
        type="button"
        class="ui-kit-page__nav-item"
        :class="{ 'ui-kit-page__nav-item_active': active === group.key }"
        @click="active = group.key"
      >
        {{ group.label }}
        <span
          v-if="group.count"
          class="ui-kit-page__nav-count"
        >{{ group.count }}</span>
      </button>
    </nav>

    <UiKitThemePanel
      :tokens="tokens"
      :css="css"
      :changed-count="changedCount"
      @set="setToken"
      @reset="resetToken"
      @reset-all="resetAll"
    />

    <div class="ui-kit-page__list">
      <UiKitControlsDemo v-if="active === 'controls'" />
      <UiKitFormsDemo v-else-if="active === 'forms'" />
      <UiKitOverlaysDemo v-else-if="active === 'overlays'" />
      <UiKitTokens v-else />
    </div>
  </div>
</template>

<style scoped lang="scss">
.ui-kit-page {
  --grid-separator-color: color-mix(in srgb, var(--app-border), white 14%);
  min-height: 100vh;
  padding: 24px;
  background: var(--app-bg);
  color: var(--app-text);
  font-family: var(--app-font-terminal);
  font-weight: 500;
}

.ui-kit-page__head {
  margin-bottom: 16px;
}

.ui-kit-page__title {
  margin: 0 0 6px;
  font-size: 20px;
  font-weight: 700;
}

.ui-kit-page__subtitle {
  margin: 0;
  color: var(--app-muted);
  font-size: 13px;

  & code {
    font-family: var(--app-font-mono);
  }
}

.ui-kit-page__nav {
  display: flex;
  gap: 4px;
  max-width: 1100px;
  margin-bottom: 12px;
  border-bottom: 1px solid var(--app-border);
}

.ui-kit-page__nav-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 7px 12px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--app-muted);
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;

  &:hover {
    color: var(--app-text);
  }
}

.ui-kit-page__nav-item_active {
  border-bottom-color: var(--app-accent);
  color: var(--app-accent);
}

.ui-kit-page__nav-count {
  padding: 0 5px;
  border-radius: 8px;
  background: var(--app-surface-strong);
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 10px;
  font-weight: 400;
}

.ui-kit-page__list {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 1100px;
}
</style>
