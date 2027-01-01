<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  modelValue: number
  min?: number
  max?: number
  step?: number
  label?: string
  valueLabel?: string
  barColor?: string
  disabled?: boolean
}>(), {
  min: 0,
  max: 100,
  step: 1,
  label: '',
  valueLabel: '',
  barColor: '',
  disabled: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: number]
  commit: [value: number]
}>()

const fillPercent = computed<number>(() => {
  const span = props.max - props.min
  if (span <= 0) return 0
  const ratio = (props.modelValue - props.min) / span
  return Math.min(100, Math.max(0, ratio * 100))
})

const text = computed<string>(() => props.valueLabel || String(props.modelValue))

const onInput = (event: Event): void => {
  emit('update:modelValue', Number((event.target as HTMLInputElement).value))
}

const onChange = (event: Event): void => {
  emit('commit', Number((event.target as HTMLInputElement).value))
}
</script>

<template>
  <div
    class="ui-term-fill-slider"
    :class="{ 'ui-term-fill-slider_disabled': disabled }"
    :style="props.barColor ? { '--ui-term-fill-slider-bar': props.barColor } : undefined"
  >
    <div
      class="ui-term-fill-slider__bar"
      :style="{ width: `${fillPercent}%` }"
    />
    <span
      v-if="label"
      class="ui-term-fill-slider__label"
    >{{ label }}</span>
    <span class="ui-term-fill-slider__value">{{ text }}</span>
    <input
      type="range"
      class="ui-term-fill-slider__input"
      :min="min"
      :max="max"
      :step="step"
      :value="modelValue"
      :disabled="disabled"
      @input="onInput"
      @change="onChange"
    >
  </div>
</template>

<style scoped lang="scss">
.ui-term-fill-slider {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: var(--ui-term-fill-slider-height, 28px);
  padding: var(--ui-term-fill-slider-padding, 0 8px);
  border: 1px solid var(--ui-term-fill-slider-border-color, var(--app-border));
  border-radius: var(--ui-term-fill-slider-radius, var(--app-radius-sm));
  background: var(--ui-term-fill-slider-bg, color-mix(in srgb, var(--app-surface), black 8%));
  overflow: hidden;
  user-select: none;
  -webkit-user-select: none;

  &:focus-within {
    border-color: color-mix(in srgb, var(--ui-term-fill-slider-bar, var(--app-accent)), white 22%);
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--ui-term-fill-slider-bar, var(--app-accent)), transparent 72%);
  }
}

.ui-term-fill-slider__bar {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--ui-term-fill-slider-bar, var(--app-accent));
  pointer-events: none;
}

.ui-term-fill-slider__label,
.ui-term-fill-slider__value {
  position: relative;
  z-index: 1;
  font-size: var(--ui-term-fill-slider-font-size, 12px);
  white-space: nowrap;
  pointer-events: none;
}

.ui-term-fill-slider__label {
  color: var(--ui-term-fill-slider-label-color, var(--app-muted));
}

.ui-term-fill-slider__value {
  margin-left: auto;
  color: var(--ui-term-fill-slider-value-color, var(--app-text));
  font-variant-numeric: tabular-nums;
}

.ui-term-fill-slider__input {
  position: absolute;
  inset: 0;
  z-index: 2;
  width: 100%;
  height: 100%;
  margin: 0;
  border: 0;
  opacity: 0;
  background: transparent;
  cursor: ew-resize;
  appearance: none;
  -webkit-appearance: none;

  &:focus {
    outline: none;
  }

  &:disabled {
    cursor: default;
  }
}

.ui-term-fill-slider_disabled {
  opacity: 0.5;
}
</style>
