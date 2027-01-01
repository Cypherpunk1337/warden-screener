<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  modelValue: number
  min?: number
  max?: number
  step?: number
  valueLabel?: string
  showValue?: boolean
  disabled?: boolean
}>(), {
  min: 0,
  max: 100,
  step: 1,
  valueLabel: '',
  showValue: true,
  disabled: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: number]
}>()

const label = computed<string>(() => props.valueLabel || String(props.modelValue))

const onInput = (event: Event): void => {
  emit('update:modelValue', Number((event.target as HTMLInputElement).value))
}
</script>

<template>
  <span
    class="ui-term-slider"
    :class="{ 'ui-term-slider_disabled': disabled }"
  >
    <input
      type="range"
      class="ui-term-slider__input"
      :min="min"
      :max="max"
      :step="step"
      :value="modelValue"
      :disabled="disabled"
      @input="onInput"
    >
    <span
      v-if="showValue"
      class="ui-term-slider__value"
    >{{ label }}</span>
  </span>
</template>

<style scoped lang="scss">
.ui-term-slider {
  display: inline-flex;
  align-items: center;
  gap: var(--ui-term-slider-gap, 8px);
  min-width: 0;
  width: 100%;
}

.ui-term-slider__input {
  flex: 1 1 auto;
  min-width: 0;
  margin: 0;
  accent-color: var(--ui-term-slider-accent, var(--app-accent));
  cursor: pointer;
}

.ui-term-slider__value {
  flex-shrink: 0;
  min-width: var(--ui-term-slider-value-width, 34px);
  color: var(--ui-term-slider-value-color, var(--app-muted));
  font-family: var(--app-font-mono);
  font-size: var(--ui-term-slider-value-size, 11px);
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.ui-term-slider_disabled {
  opacity: 0.5;

  & .ui-term-slider__input {
    cursor: default;
  }
}
</style>
