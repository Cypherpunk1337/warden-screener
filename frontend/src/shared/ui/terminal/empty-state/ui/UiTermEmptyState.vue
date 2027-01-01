<script setup lang="ts">
withDefaults(defineProps<{
  title: string
  hint?: string
  variant?: 'block' | 'inline'
  boxed?: boolean
}>(), {
  hint: '',
  variant: 'block',
  boxed: false,
})
</script>

<template>
  <div
    class="ui-term-empty-state"
    :class="[`ui-term-empty-state_${variant}`, { 'ui-term-empty-state_boxed': boxed }]"
  >
    <div class="ui-term-empty-state__title">{{ title }}</div>
    <p
      v-if="hint"
      class="ui-term-empty-state__hint"
    >
      {{ hint }}
    </p>
    <div
      v-if="$slots.default"
      class="ui-term-empty-state__action"
    >
      <slot />
    </div>
  </div>
</template>

<style scoped lang="scss">
.ui-term-empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--ui-term-empty-state-gap, 6px);
  text-align: center;
  color: var(--ui-term-empty-state-hint-color, var(--app-muted));
}

.ui-term-empty-state_block {
  padding: var(--ui-term-empty-state-padding, 24px 16px);

  & .ui-term-empty-state__title {
    color: var(--ui-term-empty-state-title-color, var(--app-text));
    font-size: var(--ui-term-empty-state-title-size, 14px);
    font-weight: var(--ui-term-empty-state-title-weight, 600);
  }
}

.ui-term-empty-state_inline {
  padding: var(--ui-term-empty-state-padding, 16px 10px);

  & .ui-term-empty-state__title {
    color: var(--ui-term-empty-state-title-color, inherit);
    font-size: var(--ui-term-empty-state-title-size, inherit);
    font-weight: var(--ui-term-empty-state-title-weight, 400);
  }
}

.ui-term-empty-state_boxed {
  border: 1px solid var(--ui-term-empty-state-border-color, var(--app-border));
  border-radius: var(--ui-term-empty-state-radius, 12px);
  background: var(--ui-term-empty-state-bg, var(--app-surface));
  box-shadow: var(--ui-term-empty-state-shadow, var(--app-shadow-hard));
}

.ui-term-empty-state__hint {
  margin: 0;
  max-width: 46ch;
  font-size: var(--ui-term-empty-state-hint-size, 12px);
}

.ui-term-empty-state__action {
  margin-top: 6px;
}
</style>
