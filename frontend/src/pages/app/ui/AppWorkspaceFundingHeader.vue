<script setup lang="ts">
import type { WidgetInstance } from '../model/useWorkspaces'

defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
}>()
</script>

<template>
  <div class="ws-funding-header">
    <span class="ws-funding-header__title">Фандинг</span>
    <span class="ws-funding-header__spacer"></span>
    <button
      type="button"
      class="ws-funding-header__btn"
      data-ws-tooltip="Удалить виджет"
      data-ws-tooltip-placement="bottom-end"
      aria-label="Удалить виджет"
      @mousedown.stop
      @click="emit('remove')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 18L18 6M6 6l12 12" />
      </svg>
    </button>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-funding-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-funding-header__title {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-text);
    white-space: nowrap;
  }

  & .ws-funding-header__spacer {
    flex: 1;
  }

  & .ws-funding-header__btn {
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    position: relative;
    flex-shrink: 0;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }
}
</style>
