<script setup lang="ts">
withDefaults(defineProps<{
  label: string
  size?: number
  iconSize?: number
  tooltip?: string
  tooltipPlacement?: 'bottom-center' | 'bottom-start' | 'bottom-end'
  active?: boolean
  disabled?: boolean
}>(), {
  size: 22,
  iconSize: 14,
  tooltip: '',
  tooltipPlacement: 'bottom-center',
  active: false,
  disabled: false,
})

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()
</script>

<template>
  <button
    type="button"
    class="ui-term-icon-button"
    :class="{ 'ui-term-icon-button_active': active }"
    :style="{ '--ui-term-icon-button-size': `${size}px`, '--ui-term-icon-button-icon-size': `${iconSize}px` }"
    :disabled="disabled"
    :aria-label="label"
    :aria-pressed="active"
    :data-ws-tooltip="tooltip || undefined"
    :data-ws-tooltip-placement="tooltip ? tooltipPlacement : undefined"
    @mousedown.stop
    @click="emit('click', $event)"
  >
    <slot />
  </button>
</template>

<style scoped lang="scss">
.ui-term-icon-button {
  position: relative;
  width: var(--ui-term-icon-button-size);
  height: var(--ui-term-icon-button-size);
  padding: 0;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--ui-term-icon-button-radius, 6px);
  background: var(--ui-term-icon-button-bg, transparent);
  color: var(--ui-term-icon-button-color, var(--app-muted));
  cursor: pointer;

  & :deep(svg) {
    width: var(--ui-term-icon-button-icon-size);
    height: var(--ui-term-icon-button-icon-size);
    display: block;
  }

  &:hover:not(:disabled) {
    color: var(--ui-term-icon-button-color-hover, var(--app-text));
    background: var(--ui-term-icon-button-bg-hover, var(--app-surface-strong));
  }

  &:disabled {
    opacity: var(--ui-term-icon-button-disabled-opacity, 0.4);
    cursor: default;
  }
}

.ui-term-icon-button_active {
  color: var(--ui-term-icon-button-color-active, var(--app-accent));
}
</style>
