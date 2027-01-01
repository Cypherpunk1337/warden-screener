<script setup lang="ts">
withDefaults(defineProps<{
  label: string
  canGoPrev?: boolean
  canGoNext?: boolean
  prevTitle?: string
  nextTitle?: string
}>(), {
  canGoPrev: true,
  canGoNext: true,
  prevTitle: 'Предыдущая страница',
  nextTitle: 'Следующая страница',
})

const emit = defineEmits<{
  prev: []
  next: []
}>()
</script>

<template>
  <div class="ui-term-pager">
    <button
      type="button"
      class="ui-term-pager__button"
      :disabled="!canGoPrev"
      :aria-label="prevTitle"
      :data-ws-tooltip="canGoPrev ? prevTitle : undefined"
      data-ws-tooltip-placement="bottom-end"
      @click="emit('prev')"
    >
      <svg
        viewBox="0 0 24 24"
        fill="none"
        aria-hidden="true"
      >
        <path
          d="M10.5 19.5L3 12M3 12L10.5 4.5M3 12H21"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </svg>
    </button>
    <span class="ui-term-pager__label">{{ label }}</span>
    <button
      type="button"
      class="ui-term-pager__button"
      :disabled="!canGoNext"
      :aria-label="nextTitle"
      :data-ws-tooltip="canGoNext ? nextTitle : undefined"
      data-ws-tooltip-placement="bottom-end"
      @click="emit('next')"
    >
      <svg
        viewBox="0 0 24 24"
        fill="none"
        aria-hidden="true"
      >
        <path
          d="M13.5 4.5L21 12M21 12L13.5 19.5M3 12H21"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </svg>
    </button>
  </div>
</template>

<style scoped lang="scss">
.ui-term-pager {
  display: inline-flex;
  align-items: center;
  gap: var(--ui-term-pager-gap, 6px);
}

.ui-term-pager__button {
  position: relative;
  width: var(--ui-term-pager-button-size, 22px);
  height: var(--ui-term-pager-button-size, 22px);
  padding: 0;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--ui-term-pager-radius, 6px);
  background: transparent;
  color: var(--ui-term-pager-color, var(--app-muted));
  cursor: pointer;

  & > svg {
    width: var(--ui-term-pager-icon-size, 14px);
    height: var(--ui-term-pager-icon-size, 14px);
    display: block;
  }

  &:hover:not(:disabled) {
    color: var(--ui-term-pager-color-hover, var(--app-text));
    background: var(--ui-term-pager-bg-hover, var(--app-surface-strong));
  }

  &:disabled {
    opacity: 0.35;
    cursor: default;
  }
}

.ui-term-pager__label {
  min-width: var(--ui-term-pager-label-width, 48px);
  color: var(--ui-term-pager-label-color, var(--app-text));
  font-family: var(--app-font-mono);
  font-size: var(--ui-term-pager-font-size, 11px);
  font-variant-numeric: tabular-nums;
  text-align: center;
  white-space: nowrap;
}
</style>
