<script setup lang="ts">
withDefaults(defineProps<{
  modelValue: boolean
  label: string
  hint?: string
  variant?: 'row' | 'inline'
  disabled?: boolean
}>(), {
  hint: '',
  variant: 'row',
  disabled: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
}>()

const onChange = (event: Event): void => {
  emit('update:modelValue', (event.target as HTMLInputElement).checked)
}
</script>

<template>
  <div class="ui-term-switch">
    <label
      class="ui-term-switch__row"
      :class="[`ui-term-switch__row_${variant}`, { 'ui-term-switch__row_disabled': disabled }]"
    >
      <input
        type="checkbox"
        class="ui-term-switch__input"
        :checked="modelValue"
        :disabled="disabled"
        @change="onChange"
      >
      <span class="ui-term-switch__label">{{ label }}</span>
    </label>
    <p
      v-if="hint"
      class="ui-term-switch__hint"
    >
      {{ hint }}
    </p>
  </div>
</template>

<style scoped lang="scss">
.ui-term-switch__row {
  display: flex;
  align-items: center;
  gap: var(--ui-term-switch-gap, 10px);
  cursor: pointer;
  user-select: none;
}

.ui-term-switch__row_row {
  padding: var(--ui-term-switch-padding, 8px 10px);
  border-radius: var(--ui-term-switch-radius, 6px);

  &:hover {
    background: var(--ui-term-switch-bg-hover, rgb(var(--app-overlay-rgb) / 4%));
  }

  & .ui-term-switch__label {
    color: var(--ui-term-switch-label-color, var(--app-text));
    font-size: var(--ui-term-switch-label-size, 13px);
  }
}

.ui-term-switch__row_inline {
  flex-direction: row-reverse;
  justify-content: space-between;
  gap: var(--ui-term-switch-gap, 8px);

  & .ui-term-switch__label {
    flex: initial;
    color: var(--ui-term-switch-label-color, var(--app-muted));
    font-size: var(--ui-term-switch-label-size, 11px);
  }
}

.ui-term-switch__row_disabled {
  opacity: var(--ui-term-switch-disabled-opacity, 0.5);
  cursor: default;

  &:hover {
    background: transparent;
  }
}

.ui-term-switch__input {
  width: var(--ui-term-switch-box-size, 16px);
  height: var(--ui-term-switch-box-size, 16px);
  margin: 0;
  flex-shrink: 0;
  accent-color: var(--ui-term-switch-accent, var(--app-accent));
  cursor: inherit;
}

.ui-term-switch__label {
  flex: 1;
}

.ui-term-switch__hint {
  margin: 0;
  padding: 0 10px 4px 36px;
  color: var(--ui-term-switch-hint-color, var(--app-muted));
  font-size: var(--ui-term-switch-hint-size, 12px);
}
</style>
