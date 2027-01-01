<script setup lang="ts">
withDefaults(defineProps<{
  label?: string
  size?: number
  inline?: boolean
}>(), {
  label: '',
  size: 14,
  inline: false,
})
</script>

<template>
  <span
    class="ui-term-spinner"
    :class="{ 'ui-term-spinner_inline': inline }"
    :style="{ '--ui-term-spinner-size': `${size}px` }"
    role="status"
  >
    <span class="ui-term-spinner__ring" />
    <span
      v-if="label"
      class="ui-term-spinner__label"
    >{{ label }}</span>
  </span>
</template>

<style scoped lang="scss">
.ui-term-spinner {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--ui-term-spinner-gap, 8px);
  color: var(--ui-term-spinner-color, var(--app-muted));
  font-size: var(--ui-term-spinner-font-size, 11px);
}

.ui-term-spinner_inline {
  display: inline-flex;
}

.ui-term-spinner__ring {
  width: var(--ui-term-spinner-size);
  height: var(--ui-term-spinner-size);
  flex-shrink: 0;
  border: 2px solid color-mix(in srgb, currentcolor, transparent 75%);
  border-top-color: var(--ui-term-spinner-accent, var(--app-accent));
  border-radius: 50%;
  animation: ui-term-spinner-rotate 0.7s linear infinite;
}

@keyframes ui-term-spinner-rotate {
  to {
    transform: rotate(1turn);
  }
}

</style>
