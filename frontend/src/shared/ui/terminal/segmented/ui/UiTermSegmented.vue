<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

export interface UiTermSegment {
  value: string
  label: string
  disabled?: boolean
  testId?: string
  badge?: string | number
}

const props = withDefaults(defineProps<{
  modelValue: string
  options: readonly UiTermSegment[]
  variant?: 'outlined' | 'underline' | 'toggle'
  block?: boolean
}>(), {
  variant: 'outlined',
  block: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const rootRef = ref<HTMLElement | null>(null)
const thumb = ref<{ left: number; width: number } | null>(null)
let resizeObserver: ResizeObserver | null = null

const placeThumb = (): void => {
  const active = rootRef.value?.querySelector<HTMLElement>('.ui-term-segmented__item_active')
  thumb.value = active ? { left: active.offsetLeft, width: active.offsetWidth } : null
}

watch(() => [props.modelValue, props.options], () => {
  if (props.variant === 'toggle') void nextTick(placeThumb)
})

onMounted(() => {
  if (props.variant !== 'toggle' || !rootRef.value) return
  placeThumb()
  resizeObserver = new ResizeObserver(placeThumb)
  resizeObserver.observe(rootRef.value)
})

onBeforeUnmount(() => resizeObserver?.disconnect())
</script>

<template>
  <div
    ref="rootRef"
    class="ui-term-segmented"
    :class="[`ui-term-segmented_${variant}`, { 'ui-term-segmented_block': block }]"
    role="tablist"
  >
    <span
      v-if="variant === 'toggle' && thumb"
      class="ui-term-segmented__thumb"
      :style="{ width: `${thumb.width}px`, transform: `translateX(${thumb.left}px)` }"
      aria-hidden="true"
    />
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      class="ui-term-segmented__item"
      :class="{ 'ui-term-segmented__item_active': option.value === modelValue }"
      role="tab"
      :aria-selected="option.value === modelValue"
      :data-testid="option.testId"
      :disabled="option.disabled"
      @click="emit('update:modelValue', option.value)"
    >
      <span>{{ option.label }}</span>
      <span
        v-if="option.badge !== undefined"
        class="ui-term-segmented__badge"
      >{{ option.badge }}</span>
    </button>
  </div>
</template>

<style scoped lang="scss">
.ui-term-segmented {
  display: inline-flex;
  gap: var(--ui-term-segmented-gap, 2px);
  min-width: 0;
}

.ui-term-segmented_block {
  display: flex;

  & .ui-term-segmented__item {
    flex: 1 1 0;
  }
}

.ui-term-segmented__item {
  padding: var(--ui-term-segmented-padding, 3px 10px);
  background: var(--ui-term-segmented-bg, transparent);
  color: var(--ui-term-segmented-color, var(--app-muted));
  font: inherit;
  font-size: var(--ui-term-segmented-font-size, 11px);
  font-weight: var(--ui-term-segmented-font-weight, inherit);
  white-space: nowrap;
  cursor: pointer;

  &:disabled {
    opacity: 0.4;
    cursor: default;
  }
}

.ui-term-segmented_outlined .ui-term-segmented__item {
  border: 1px solid var(--ui-term-segmented-border-color, var(--app-border));
  border-radius: var(--ui-term-segmented-radius, var(--app-radius-sm));

  &:hover:not(:disabled) {
    color: var(--ui-term-segmented-color-hover, var(--app-text));
    border-color: var(--ui-term-segmented-color-hover, var(--app-text));
  }
}

.ui-term-segmented_outlined .ui-term-segmented__item_active {
  border-color: var(--ui-term-segmented-border-active, var(--app-accent));
  background: var(--ui-term-segmented-bg-active, transparent);
  color: var(--ui-term-segmented-color-active, var(--app-accent));
  font-weight: var(--ui-term-segmented-weight-active, inherit);
}

.ui-term-segmented_underline .ui-term-segmented__item {
  border: none;
  border-bottom: 2px solid transparent;
  border-radius: 0;

  &:hover:not(:disabled) {
    color: var(--ui-term-segmented-color-hover, var(--app-text));
  }
}

.ui-term-segmented_underline .ui-term-segmented__item_active {
  border-bottom-color: var(--ui-term-segmented-border-active, var(--app-accent));
  color: var(--ui-term-segmented-color-active, var(--app-text));
  font-weight: var(--ui-term-segmented-weight-active, inherit);
}
.ui-term-segmented_toggle {
  position: relative;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--ui-term-segmented-border-color, var(--app-border));
  border-radius: var(--ui-term-segmented-toggle-radius, 4px);
  background: var(--ui-term-segmented-track-bg, var(--app-header-bg));
  box-shadow: inset 0 1px 2px rgb(0 0 0 / 30%);
}

.ui-term-segmented__thumb {
  position: absolute;
  top: 3px;
  bottom: 3px;
  left: 0;
  border: 1px solid var(--ui-term-segmented-thumb-border, rgb(var(--app-overlay-rgb) / 12%));
  border-radius: 3px;
  background: var(--ui-term-segmented-thumb-bg, rgb(var(--app-overlay-rgb) / 10%));
  box-shadow: 0 1px 3px rgb(0 0 0 / 60%);
  transition: transform 0.22s cubic-bezier(0.4, 0, 0.2, 1), width 0.22s cubic-bezier(0.4, 0, 0.2, 1);
  pointer-events: none;
}

.ui-term-segmented_toggle .ui-term-segmented__item {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: var(--ui-term-segmented-padding, 4px 14px);
  border: none;
  border-radius: 3px;
  transition: color 0.2s ease, background-color 0.2s ease;

  &:hover:not(:disabled):not(.ui-term-segmented__item_active) {
    background: var(--ui-term-segmented-bg-hover, color-mix(in srgb, var(--app-text), transparent 92%));
    color: var(--ui-term-segmented-color-hover, var(--app-text));
  }
}

.ui-term-segmented_toggle .ui-term-segmented__item_active {
  color: var(--ui-term-segmented-color-active, var(--app-text-strong));
  font-weight: var(--ui-term-segmented-weight-active, inherit);
}

.ui-term-segmented__badge {
  min-width: 18px;
  padding: 1px 6px;
  border-radius: var(--app-radius-md);
  background: rgb(var(--app-overlay-rgb) / 7%);
  color: var(--app-muted);
  font-size: 0.9em;
  font-variant-numeric: tabular-nums;
  line-height: 1.3;
}

.ui-term-segmented__item_active .ui-term-segmented__badge {
  background: rgb(var(--app-overlay-rgb) / 12%);
  color: var(--app-text);
}
</style>
