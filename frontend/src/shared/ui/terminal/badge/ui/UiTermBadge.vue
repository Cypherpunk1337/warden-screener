<script setup lang="ts">
withDefaults(defineProps<{
  tone?: 'accent' | 'success' | 'danger' | 'muted'
  outlined?: boolean
}>(), {
  tone: 'muted',
  outlined: false,
})
</script>

<template>
  <span
    class="ui-term-badge"
    :class="[`ui-term-badge_${tone}`, { 'ui-term-badge_outlined': outlined }]"
  >
    <slot />
  </span>
</template>

<style scoped lang="scss">
.ui-term-badge {
  display: inline-flex;
  align-items: center;
  padding: 0 var(--ui-term-badge-padding-x, 4px);
  border: 1px solid transparent;
  border-radius: var(--ui-term-badge-radius, var(--app-radius-sm));
  background: var(--ui-term-badge-bg, color-mix(in srgb, var(--ui-term-badge-color, var(--ui-term-badge-tone)), transparent 86%));
  color: var(--ui-term-badge-color, var(--ui-term-badge-tone));
  font-family: var(--ui-term-badge-font-family, var(--app-font-mono));
  font-size: var(--ui-term-badge-font-size, 9px);
  line-height: var(--ui-term-badge-line-height, 14px);
  letter-spacing: var(--ui-term-badge-letter-spacing, normal);
  text-transform: var(--ui-term-badge-text-transform, none);
  white-space: nowrap;
}

.ui-term-badge_outlined {
  border-color: var(--ui-term-badge-color, var(--ui-term-badge-tone));
  background: transparent;
}

.ui-term-badge_accent {
  --ui-term-badge-tone: var(--app-accent);
}

.ui-term-badge_success {
  --ui-term-badge-tone: var(--app-success);
}

.ui-term-badge_danger {
  --ui-term-badge-tone: var(--app-danger);
}

.ui-term-badge_muted {
  --ui-term-badge-tone: var(--app-muted);
}
</style>
