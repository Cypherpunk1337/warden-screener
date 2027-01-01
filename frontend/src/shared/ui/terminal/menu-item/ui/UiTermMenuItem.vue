<script setup lang="ts">
withDefaults(defineProps<{
  active?: boolean
  danger?: boolean
  disabled?: boolean
}>(), {
  active: false,
  danger: false,
  disabled: false,
})

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()
</script>

<template>
  <button
    type="button"
    class="ui-term-menu-item"
    :class="{
      'ui-term-menu-item_active': active,
      'ui-term-menu-item_danger': danger,
    }"
    :disabled="disabled"
    @click="emit('click', $event)"
  >
    <slot />
  </button>
</template>

<style scoped lang="scss">
.ui-term-menu-item {
  display: flex;
  align-items: center;
  gap: var(--ui-term-menu-item-gap, 10px);
  width: 100%;
  padding: var(--ui-term-menu-item-padding, 6px 10px);
  border: none;
  border-radius: var(--ui-term-menu-item-radius, 0);
  background: transparent;
  color: var(--ui-term-menu-item-color, var(--app-text));
  font: inherit;
  font-size: var(--ui-term-menu-item-font-size, 13px);
  text-align: left;
  cursor: pointer;

  & :deep(svg) {
    width: 16px;
    height: 16px;
    flex-shrink: 0;
  }

  &:hover:not(:disabled) {
    background: var(--ui-term-menu-item-bg-hover, rgb(var(--app-overlay-rgb) / 6%));
  }

  &:disabled {
    opacity: 0.45;
    cursor: default;
  }
}

.ui-term-menu-item_active {
  color: var(--ui-term-menu-item-color-active, var(--app-accent));
}

.ui-term-menu-item_danger {
  color: var(--ui-term-menu-item-color-danger, var(--app-danger));
}
</style>
