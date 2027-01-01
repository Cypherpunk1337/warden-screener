<script setup lang="ts">
export type UiTermTooltipPlacement =
  | 'top-start'
  | 'top-center'
  | 'top-end'
  | 'bottom-start'
  | 'bottom-center'
  | 'bottom-end'
  | 'left'
  | 'right'

import { computed, ref } from 'vue'

const EDGE_GAP = 8

const props = withDefaults(defineProps<{
  text: string
  placement?: UiTermTooltipPlacement
  disabled?: boolean
}>(), {
  placement: 'bottom-center',
  disabled: false,
})

const rootRef = ref<HTMLElement | null>(null)
const bubbleRef = ref<HTMLElement | null>(null)
const edgeAlign = ref<'start' | 'end' | null>(null)

const effectivePlacement = computed<UiTermTooltipPlacement>(() => {
  if (!edgeAlign.value || props.placement === 'left' || props.placement === 'right') return props.placement
  const side = props.placement.startsWith('top') ? 'top' : 'bottom'
  return `${side}-${edgeAlign.value}`
})

const onEnter = (): void => {
  const root = rootRef.value
  const bubble = bubbleRef.value
  if (!root || !bubble) return
  const rootRect = root.getBoundingClientRect()
  const width = bubble.offsetWidth
  const center = rootRect.left + rootRect.width / 2
  if (center + width / 2 > window.innerWidth - EDGE_GAP) {
    edgeAlign.value = 'end'
  } else if (center - width / 2 < EDGE_GAP) {
    edgeAlign.value = 'start'
  } else {
    edgeAlign.value = null
  }
}
</script>

<template>
  <span
    ref="rootRef"
    class="ui-term-tooltip"
    @mouseenter="onEnter"
  >
    <slot />
    <span
      v-if="text && !disabled"
      ref="bubbleRef"
      class="ui-term-tooltip__bubble"
      :class="`ui-term-tooltip__bubble_${effectivePlacement}`"
      role="tooltip"
    >{{ text }}</span>
  </span>
</template>

<style scoped lang="scss">
.ui-term-tooltip {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.ui-term-tooltip__bubble {
  position: absolute;
  z-index: var(--z-tooltip);
  width: max-content;
  max-width: var(--ui-term-tooltip-max-width, 240px);
  padding: var(--ui-term-tooltip-padding, 4px 8px);
  border: 1px solid var(--ui-term-tooltip-border-color, var(--app-border));
  border-radius: var(--ui-term-tooltip-radius, var(--app-radius-sm));
  background: var(--ui-term-tooltip-bg, var(--app-surface-strong));
  color: var(--ui-term-tooltip-color, var(--app-text));
  font-size: var(--ui-term-tooltip-font-size, 11px);
  font-weight: 400;
  line-height: 1.35;
  text-align: left;
  text-transform: none;
  letter-spacing: normal;
  white-space: normal;
  pointer-events: none;
  opacity: 0;
  transition: opacity 0.1s ease;
}

.ui-term-tooltip:hover:not(:focus-within) > .ui-term-tooltip__bubble {
  opacity: 1;
}

.ui-term-tooltip__bubble_top-start {
  left: 0;
  bottom: calc(100% + 6px);
}

.ui-term-tooltip__bubble_top-center {
  left: 50%;
  bottom: calc(100% + 6px);
  transform: translateX(-50%);
}

.ui-term-tooltip__bubble_top-end {
  right: 0;
  bottom: calc(100% + 6px);
}

.ui-term-tooltip__bubble_bottom-start {
  left: 0;
  top: calc(100% + 6px);
}

.ui-term-tooltip__bubble_bottom-center {
  left: 50%;
  top: calc(100% + 6px);
  transform: translateX(-50%);
}

.ui-term-tooltip__bubble_bottom-end {
  right: 0;
  top: calc(100% + 6px);
}

.ui-term-tooltip__bubble_left {
  right: calc(100% + 6px);
  top: 50%;
  transform: translateY(-50%);
}

.ui-term-tooltip__bubble_right {
  left: calc(100% + 6px);
  top: 50%;
  transform: translateY(-50%);
}
</style>
