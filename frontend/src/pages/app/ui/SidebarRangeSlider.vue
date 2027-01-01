<script setup lang="ts">
import { computed } from 'vue'
import type { SidebarFilterRange } from '../model/useSidebarFilters'

interface Props {
  value: number | null
  range: SidebarFilterRange
  formatValue: (v: number) => string
  barColor?: string
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:value': [value: number]
}>()

const index = computed<number>(() =>
  props.value !== null ? props.range.valueToIndex(props.value) : 0,
)

const fillPercent = computed<number>(() => {
  if (props.range.maxIndex <= 0) return 0
  return (index.value / props.range.maxIndex) * 100
})

const displayValue = computed<string>(() =>
  props.value !== null ? props.formatValue(props.value) : props.formatValue(props.range.indexToValue(0)),
)

const onInput = (e: Event): void => {
  const target = e.target as HTMLInputElement
  const next = Number(target.value)
  if (!Number.isFinite(next)) return
  emit('update:value', props.range.indexToValue(next))
}
</script>

<template>
  <div
    class="range-slider"
    :style="{ '--range-slider-color': props.barColor ?? 'var(--app-accent)' }"
  >
    <div
      class="range-slider__bar"
      :style="{ width: fillPercent + '%' }"
    />
    <span class="range-slider__value">{{ displayValue }}</span>
    <input
      class="range-slider__range"
      type="range"
      :min="0"
      :max="range.maxIndex"
      :step="1"
      :value="index"
      @input="onInput"
    >
  </div>
</template>

<style lang="scss" scoped>
.range-slider {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--grid-separator-color);
  background: color-mix(in srgb, var(--app-surface), black 8%);
  overflow: hidden;
  user-select: none;
  -webkit-user-select: none;

  &:focus-within {
    border-color: color-mix(in srgb, var(--range-slider-color), white 22%);
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--range-slider-color), transparent 72%);
  }

  &__bar {
    position: absolute;
    inset: 0 auto 0 0;
    background: var(--range-slider-color);
    pointer-events: none;
  }

  &__value {
    position: relative;
    z-index: 1;
    color: var(--app-text);
    white-space: nowrap;
    pointer-events: none;
  }

  &__range {
    position: absolute;
    inset: 0;
    z-index: 2;
    width: 100%;
    height: 100%;
    margin: 0;
    border: 0;
    opacity: 0;
    cursor: ew-resize;
    appearance: none;
    -webkit-appearance: none;
    background: transparent;

    &:focus {
      outline: none;
    }
  }
}
</style>
