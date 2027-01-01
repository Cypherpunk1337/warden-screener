<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { formatVolumeShort, formatTradesCount } from '../model/format'
import { SIDEBAR_COLUMN_LABELS } from '../model/useSidebarColumns'
import type { SidebarFilterOp, SidebarNumericColumnKey } from '../model/useSidebarFilters'
import { SIDEBAR_FILTER_RANGES } from '../model/useSidebarFilters'

interface Props {
  columnKey: SidebarNumericColumnKey
  op: SidebarFilterOp
  initialValue: number | null
  x: number
  y: number
}

const props = defineProps<Props>()

const emit = defineEmits<{
  apply: [value: number]
  close: []
}>()

const rootRef = ref<HTMLElement | null>(null)

const range = computed(() => SIDEBAR_FILTER_RANGES[props.columnKey])

const index = ref<number>(
  props.initialValue !== null
    ? range.value.valueToIndex(props.initialValue)
    : 0,
)

const value = computed<number>(() => range.value.indexToValue(index.value))

const fillPercent = computed<number>(() => {
  const r = range.value
  if (r.maxIndex <= 0) return 0
  return (index.value / r.maxIndex) * 100
})

const formatValue = (v: number): string => {
  switch (props.columnKey) {
    case 'volume':
      return `$${formatVolumeShort(v)}`
    case 'change':
      return `${v.toFixed(0)}%`
    case 'natr':
      return `${v.toFixed(1)}%`
    case 'natr1m30':
      return `${v.toFixed(1)}%`
    case 'natr5m14':
      return `${v.toFixed(1)}%`
    case 'range5m':
      return `${v.toFixed(1)}%`
    case 'correlation':
      return v.toFixed(1)
    case 'tradesCount':
      return formatTradesCount(v)
    case 'setup':
      return String(Math.round(v))
  }
}

const opSymbol = computed<string>(() => (props.op === '>=' ? '\u2265' : '\u2264'))

const onInput = (e: Event): void => {
  const target = e.target as HTMLInputElement
  const n = Number(target.value)
  if (!Number.isFinite(n)) return
  index.value = n
}

const onApply = (): void => {
  emit('apply', value.value)
}

const onKeydown = (e: KeyboardEvent): void => {
  if (e.key === 'Escape') {
    e.preventDefault()
    emit('close')
  } else if (e.key === 'Enter') {
    e.preventDefault()
    onApply()
  }
}

const onDocumentMousedown = (e: MouseEvent): void => {
  const target = e.target as Node | null
  if (!target) return
  if (rootRef.value && !rootRef.value.contains(target)) {
    emit('close')
  }
}

onMounted(() => {
  document.addEventListener('mousedown', onDocumentMousedown)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocumentMousedown)
})
</script>

<template>
  <div
    ref="rootRef"
    class="sidebar-filter-popup"
    :style="{ top: props.y + 'px', left: props.x + 'px' }"
  >
    <div class="sidebar-filter-popup__slider">
      <div
        class="sidebar-filter-popup__bar"
        :style="{ width: fillPercent + '%' }"
      />
      <span class="sidebar-filter-popup__label">
        {{ SIDEBAR_COLUMN_LABELS[props.columnKey] }} {{ opSymbol }}
      </span>
      <span class="sidebar-filter-popup__value">{{ formatValue(value) }}</span>
      <input
        class="sidebar-filter-popup__range"
        type="range"
        :min="0"
        :max="range.maxIndex"
        :step="1"
        :value="index"
        @input="onInput"
        @keydown="onKeydown"
      >
    </div>
    <button
      type="button"
      class="sidebar-filter-popup__apply"
      @click="onApply"
    >
      Применить
    </button>
  </div>
</template>

<style lang="scss" scoped>
.sidebar-filter-popup {
  position: fixed;
  z-index: 110;
  display: flex;
  flex-direction: column;
  width: 220px;
  background: var(--app-surface);
  border: 1px solid var(--app-border, #333);
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.45);
  user-select: none;
  -webkit-user-select: none;

  &__slider {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: 28px;
    padding: 0 8px;
    border: 1px solid var(--grid-separator-color);
    background: color-mix(in srgb, var(--app-surface), black 8%);
    overflow: hidden;

    &:focus-within {
      border-color: color-mix(in srgb, var(--app-text) 45%, transparent);
      box-shadow: none;
    }
  }

  &__bar {
    position: absolute;
    inset: 0 auto 0 0;
    background: color-mix(in srgb, var(--app-text) 22%, transparent);
    pointer-events: none;
  }

  &__label {
    position: relative;
    z-index: 1;
    color: var(--app-text);
    white-space: nowrap;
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

  &__apply {
    height: 26px;
    border: 0;
    border-top: 1px solid var(--app-border, #333);
    background: var(--app-surface-strong);
    color: var(--app-text);
    font-size: 11px;
    cursor: pointer;

    &:hover {
      background: color-mix(in srgb, var(--app-text) 18%, var(--app-surface-solid));
      color: var(--app-text-strong);
    }
  }
}
</style>
