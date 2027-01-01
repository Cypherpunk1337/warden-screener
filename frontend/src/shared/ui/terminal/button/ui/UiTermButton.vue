<script setup lang="ts">
withDefaults(defineProps<{
  tone?: 'primary' | 'ghost' | 'danger'
  size?: 'sm' | 'md'
  disabled?: boolean
  block?: boolean
}>(), {
  tone: 'ghost',
  size: 'md',
  disabled: false,
  block: false,
})

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()
</script>

<template>
  <button
    type="button"
    class="ui-term-button"
    :class="[
      `ui-term-button_${tone}`,
      `ui-term-button_${size}`,
      { 'ui-term-button_block': block },
    ]"
    :disabled="disabled"
    @click="emit('click', $event)"
  >
    <slot />
  </button>
</template>

<style scoped lang="scss">
.ui-term-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 1px solid transparent;
  border-radius: var(--ui-term-button-radius, var(--app-radius-md));
  font: inherit;
  font-weight: var(--ui-term-button-font-weight, 500);
  white-space: nowrap;
  cursor: pointer;

  & :deep(svg) {
    width: 14px;
    height: 14px;
    flex-shrink: 0;
  }

  &:disabled {
    opacity: var(--ui-term-button-disabled-opacity, 0.45);
    cursor: default;
  }
}

.ui-term-button_md {
  padding: var(--ui-term-button-padding, 7px 14px);
  font-size: var(--ui-term-button-font-size, 13px);
}

.ui-term-button_sm {
  padding: var(--ui-term-button-padding, 4px 10px);
  font-size: var(--ui-term-button-font-size, 11px);
}

.ui-term-button_block {
  width: 100%;
}

.ui-term-button_primary {
  border-color: var(--ui-term-button-color, var(--app-accent));
  background: var(--ui-term-button-color, var(--app-accent));
  color: var(--ui-term-button-text-color, #0a0a0b);

  &:hover:not(:disabled) {
    background: color-mix(in srgb, var(--ui-term-button-color, var(--app-accent)), white 12%);
  }
}

.ui-term-button_danger {
  border-color: var(--ui-term-button-color, var(--app-danger));
  background: var(--ui-term-button-color, var(--app-danger));
  color: var(--ui-term-button-text-color, #fff);

  &:hover:not(:disabled) {
    background: color-mix(in srgb, var(--ui-term-button-color, var(--app-danger)), black 10%);
  }
}

.ui-term-button_ghost {
  border-color: var(--ui-term-button-border-color, var(--app-border));
  background: transparent;
  color: var(--ui-term-button-text-color, var(--app-text));

  &:hover:not(:disabled) {
    background: var(--ui-term-button-bg-hover, rgb(var(--app-overlay-rgb) / 6%));
  }
}
</style>
