import { ref, type Ref } from 'vue'

export interface FloatingTooltipState {
  text: string
  x: number
  y: number
}

const TOOLTIP_GAP = 6
const TOOLTIP_EDGE_GAP = 8

export const useFloatingTooltip = (): {
  tooltip: Ref<FloatingTooltipState | null>
  showTooltip: (event: MouseEvent, text: string) => void
  hideTooltip: () => void
} => {
  const tooltip = ref<FloatingTooltipState | null>(null)

  const showTooltip = (event: MouseEvent, text: string): void => {
    const target = event.currentTarget as HTMLElement | null
    if (!target) return
    const rect = target.getBoundingClientRect()
    tooltip.value = {
      text,
      x: Math.max(TOOLTIP_EDGE_GAP, rect.left),
      y: rect.bottom + TOOLTIP_GAP,
    }
  }

  const hideTooltip = (): void => {
    tooltip.value = null
  }

  return { tooltip, showTooltip, hideTooltip }
}
