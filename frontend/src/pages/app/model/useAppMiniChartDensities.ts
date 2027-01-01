import { computed, inject, onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { useChartDensities } from '@/shared/composables/useChartDensities'
import type { CandlesChartDensityInput } from '@/shared/ui/candles-chart/model/densityAnnotations'
import { applyDensityView } from './density/chartFilter'
import { DensityViewKey } from './density/view'
import type { ChartDensityFilter } from './chartDensityFilters'

const LIFETIME_RECHECK_MS = 5000

interface UseAppMiniChartDensitiesParams {
  showDensities: Ref<boolean>
  symbol: Ref<string>
  baseAsset?: Ref<string | null>
  filter?: Ref<ChartDensityFilter | null>
}

export const useAppMiniChartDensities = ({
  showDensities,
  symbol,
  baseAsset,
  filter,
}: UseAppMiniChartDensitiesParams) => {
  const densityViewRef = inject(DensityViewKey, null)
  const activeSymbol = computed(() => (showDensities.value ? symbol.value : ''))
  const activeBaseAsset = computed(() => (showDensities.value ? (baseAsset?.value ?? null) : null))
  const { densityItems: chartDensities } = useChartDensities({ symbol: activeSymbol, baseAsset: activeBaseAsset })

  const densityItems = shallowRef<CandlesChartDensityInput[]>([])

  const syncDensityItems = (): void => {
    const show = showDensities.value
    const items = chartDensities.value
    if (!show) {
      densityItems.value = []
      return
    }
    const override = filter?.value ?? null
    if (override) {
      densityItems.value = override(items)
      return
    }
    if (!densityViewRef) {
      densityItems.value = items
      return
    }
    densityItems.value = applyDensityView(items, densityViewRef.value)
  }

  watch([showDensities, chartDensities, () => filter?.value], syncDensityItems, { immediate: true })
  watch(() => densityViewRef?.value, syncDensityItems)

  const lifetimeTimer = setInterval(() => {
    if (!showDensities.value) return
    if (!filter?.value && (densityViewRef?.value.minLifetimeSec ?? 0) <= 0) return
    syncDensityItems()
  }, LIFETIME_RECHECK_MS)

  onBeforeUnmount(() => clearInterval(lifetimeTimer))

  return { densityItems }
}
