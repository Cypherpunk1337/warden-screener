<script setup lang="ts">
import { ref } from 'vue'

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
  type?: 'text' | 'search' | 'password' | 'email'
  width?: string
  align?: 'left' | 'center' | 'right'
  accented?: boolean
  disabled?: boolean
}>(), {
  placeholder: '',
  type: 'text',
  width: '',
  align: 'left',
  accented: false,
  disabled: false,
})

const inputRef = ref<HTMLInputElement | null>(null)

defineExpose({
  focus: (): void => inputRef.value?.focus(),
  select: (): void => inputRef.value?.select(),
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
    ref="inputRef"
    :type="type"
    class="ui-term-text-input"
    :class="[`ui-term-text-input_${align}`, { 'ui-term-text-input_accented': accented }]"
    :style="props.width ? { width: props.width } : undefined"
    :value="modelValue"
    :placeholder="placeholder"
    :disabled="disabled"
    @input="onInput"
  >
</template>

<style scoped lang="scss">
.ui-term-text-input {
  min-width: 0;
  height: var(--ui-term-text-input-height, 24px);
  padding: var(--ui-term-text-input-padding, 0 8px);
  border: 1px solid var(--ui-term-text-input-border-color, var(--app-border));
  border-radius: var(--ui-term-text-input-radius, var(--app-radius-sm));
  background: var(--ui-term-text-input-bg, var(--app-surface));
  color: var(--ui-term-text-input-color, var(--app-text));
  font-family: inherit;
  font-size: var(--ui-term-text-input-font-size, 12px);

  &::placeholder {
    color: var(--app-muted);
  }

  &::-webkit-search-cancel-button {
    appearance: none;
    -webkit-appearance: none;
  }

  &:focus {
    outline: none;
    border-color: var(--ui-term-text-input-border-focus, var(--app-accent));
  }

  &:disabled {
    opacity: 0.5;
  }
}

.ui-term-text-input_left {
  text-align: left;
}

.ui-term-text-input_center {
  text-align: center;
}

.ui-term-text-input_right {
  text-align: right;
}

.ui-term-text-input_accented {
  border-color: var(--ui-term-text-input-border-focus, var(--app-accent));
}
</style>
