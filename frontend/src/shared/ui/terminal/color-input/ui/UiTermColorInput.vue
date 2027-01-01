<script setup lang="ts">
withDefaults(defineProps<{
  modelValue: string
  disabled?: boolean
}>(), {
  disabled: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const onInput = (event: Event): void => {
  emit('update:modelValue', (event.target as HTMLInputElement).value)
}
</script>

<template>
  <input
    type="color"
    class="ui-term-color-input"
    :value="modelValue"
    :disabled="disabled"
    @input="onInput"
  >
</template>

<style scoped lang="scss">
.ui-term-color-input {
  width: var(--ui-term-color-input-width, 26px);
  height: var(--ui-term-color-input-height, 20px);
  padding: 0;
  flex-shrink: 0;
  border: 1px solid var(--ui-term-color-input-border-color, var(--app-border));
  border-radius: var(--ui-term-color-input-radius, var(--app-radius-sm));
  background: transparent;
  cursor: pointer;

  &::-webkit-color-swatch-wrapper {
    padding: 2px;
  }

  &::-webkit-color-swatch {
    border: none;
    border-radius: calc(var(--ui-term-color-input-radius, var(--app-radius-sm)) - 1px);
  }

  &::-moz-color-swatch {
    border: none;
    border-radius: calc(var(--ui-term-color-input-radius, var(--app-radius-sm)) - 1px);
  }

  &:disabled {
    opacity: 0.5;
    cursor: default;
  }
}
</style>
