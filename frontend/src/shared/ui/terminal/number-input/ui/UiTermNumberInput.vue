<script setup lang="ts">
import { ref } from 'vue'

const props = withDefaults(defineProps<{
  modelValue: number | null
  placeholder?: string
  min?: number
  max?: number
  step?: number
  width?: string
  align?: 'left' | 'center' | 'right'
  accented?: boolean
  disabled?: boolean
}>(), {
  placeholder: '',
  width: '',
  align: 'center',
  accented: false,
  disabled: false,
})

const inputRef = ref<HTMLInputElement | null>(null)

defineExpose({
  focus: (): void => inputRef.value?.focus(),
  select: (): void => inputRef.value?.select(),
})

const emit = defineEmits<{
  'update:modelValue': [value: number | null]
}>()

const onInput = (event: Event): void => {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (raw === '') {
    emit('update:modelValue', null)
    return
  }
  const parsed = Number.parseFloat(raw)
  emit('update:modelValue', Number.isFinite(parsed) ? parsed : null)
}

const onBlur = (): void => {
  const value = props.modelValue
  if (value !== null) {
    const min = props.min
    const max = props.max
    const clamped = Math.min(
      max === undefined ? value : max,
      Math.max(min === undefined ? value : min, value),
    )
    if (clamped !== value) {
      emit('update:modelValue', clamped)
      return
    }
  }
  if (inputRef.value !== null) inputRef.value.value = value === null ? '' : String(value)
}
</script>

<template>
  <input
    ref="inputRef"
    type="number"
    class="ui-term-number-input"
    :class="[`ui-term-number-input_${align}`, { 'ui-term-number-input_accented': accented }]"
    :style="props.width ? { width: props.width } : undefined"
    :value="modelValue ?? ''"
    :placeholder="placeholder"
    :min="min"
    :max="max"
    :step="step"
    :disabled="disabled"
    @input="onInput"
    @blur="onBlur"
  >
</template>

<style scoped lang="scss">
.ui-term-number-input {
  min-width: 0;
  height: var(--ui-term-number-input-height, 24px);
  padding: var(--ui-term-number-input-padding, 0 6px);
  border: 1px solid var(--ui-term-number-input-border-color, var(--app-border));
  border-radius: var(--ui-term-number-input-radius, var(--app-radius-sm));
  background: var(--ui-term-number-input-bg, var(--app-surface));
  color: var(--ui-term-number-input-color, var(--app-text));
  font-family: inherit;
  font-size: var(--ui-term-number-input-font-size, 11px);
  font-variant-numeric: tabular-nums;
  appearance: textfield;
  -moz-appearance: textfield;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    appearance: none;
    -webkit-appearance: none;
    margin: 0;
  }

  &::placeholder {
    color: var(--app-muted);
  }

  &:focus {
    outline: none;
    border-color: var(--ui-term-number-input-border-focus, var(--app-accent));
  }

  &:disabled {
    opacity: 0.5;
  }
}

.ui-term-number-input_left {
  text-align: left;
}

.ui-term-number-input_center {
  text-align: center;
}

.ui-term-number-input_right {
  text-align: right;
}

.ui-term-number-input_accented {
  border-color: var(--ui-term-number-input-border-focus, var(--app-accent));
}
</style>
