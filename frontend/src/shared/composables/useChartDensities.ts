import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { apiClient } from '@/shared/api'
import { useRealtimeDensities } from './useRealtimeDensities'
import { useDensityMode } from './useDensityMode'
import type { RealtimeDensityItem } from './useRealtimeDensities'
import { DENSITY_MAX_DISTANCE_PERCENT } from '@/pages/app/model/density/settings'
import type { CandlesChartDensityInput } from '@/shared/ui/candles-chart/model/densityAnnotations'

interface UseChartDensitiesParams {
  symbol: Ref<string>
  baseAsset?: Ref<string | null>
}

export const toChartDensity = (item: RealtimeDensityItem): CandlesChartDensityInput | null => {
  if (item.price <= 0) {
    return null
  }
  const firstSeenAt =
    item.crossed_1x_at !== undefined && Number.isFinite(item.crossed_1x_at)
      ? Math.max(0, Math.floor(item.crossed_1x_at))
      : null
  return {
    densityKey: item.key,
    exchange: item.exchange,
    marketType: item.market_type,
    baseAsset: item.base_asset,
    side: item.side,
    price: item.price,
    firstSeenAt,
    notionalUsd: item.volume_usdt,
    baseSize: item.base_size,
    sizeClass: item.size_class === 'small' || item.size_class === 'medium' || item.size_class === 'large' ? item.size_class : null,
    color: null,
    distancePercent: item.distance_percent,
    priceFrom: item.kind === 'cluster' && typeof item.price_from === 'number' ? item.price_from : null,
    priceTo: item.kind === 'cluster' && typeof item.price_to === 'number' ? item.price_to : null,
    ratio: typeof item.ratio === 'number' ? item.ratio : null,
    ratioBasis: 'level',
    sizeLabel: '',
    levels: (item.levels ?? []).map((level) => ({ price: level.price, volumeUsd: level.volume_usdt })),
  }
}

const densitySortValue = (left: CandlesChartDensityInput, right: CandlesChartDensityInput): number => {
  if (left.price !== right.price) {
    return left.price - right.price
  }
  return left.densityKey.localeCompare(right.densityKey)
}

export const useChartDensities = ({ symbol, baseAsset }: UseChartDensitiesParams) => {
  const densityItems = shallowRef<CandlesChartDensityInput[]>([])
  const { densityMode } = useDensityMode()
  let subscriptionKey = ''

  const {
    densities: realtimeDensityItems,
    replaceFromApi,
    subscribe: subscribeDensities,
    unsubscribe: unsubscribeDensities,
  } = useRealtimeDensities({ autoConnect: false })

  const useBaseAssetMode = (): boolean => {
    const v = baseAsset?.value
    return typeof v === 'string' && v.trim().length > 0
  }

  const syncItems = (): void => {
    const baseAssetMode = useBaseAssetMode()
    const matcher = baseAssetMode
      ? (item: RealtimeDensityItem): boolean => item.base_asset.toUpperCase() === (baseAsset!.value ?? '').toUpperCase()
      : (item: RealtimeDensityItem): boolean => item.symbol.toUpperCase() === symbol.value.toUpperCase()
    densityItems.value = realtimeDensityItems.value
      .filter((item) => matcher(item) && Math.abs(item.distance_percent) <= DENSITY_MAX_DISTANCE_PERCENT)
      .map(toChartDensity)
      .filter((item): item is CandlesChartDensityInput => item !== null)
      .sort(densitySortValue)
  }

  const syncSubscription = (): void => {
    const baseAssetMode = useBaseAssetMode()
    const normalizedBaseAsset = (baseAsset?.value ?? '').trim().toUpperCase()
    const normalizedSymbol = symbol.value.trim().toUpperCase()
    const mode = densityMode.value
    const nextKey = `${mode}|${baseAssetMode ? `base:${normalizedBaseAsset}` : `symbol:${normalizedSymbol}`}`

    if (!normalizedSymbol && !baseAssetMode) {
      if (subscriptionKey) {
        unsubscribeDensities()
        subscriptionKey = ''
      }
      densityItems.value = []
      return
    }

    if (subscriptionKey !== nextKey) {
      densityItems.value = []
      subscriptionKey = nextKey
      apiClient.getActiveDensities(mode).then((items) => {
        const filtered = baseAssetMode
          ? items.filter((item) => item.base_asset.toUpperCase() === normalizedBaseAsset)
          : items.filter((item) => item.symbol.toUpperCase() === normalizedSymbol)
        if (subscriptionKey === nextKey) {
          replaceFromApi(filtered)
          syncItems()
        }
      }).catch(() => {})
    }
    if (baseAssetMode) {
      subscribeDensities({ baseAsset: normalizedBaseAsset, mode })
    } else {
      subscribeDensities({ symbol: normalizedSymbol, mode })
    }
  }

  watch(realtimeDensityItems, () => {
    syncItems()
  })

  watch(
    [() => symbol.value, () => baseAsset?.value ?? null, () => densityMode.value],
    () => {
      syncSubscription()
    },
    { immediate: true },
  )

  onBeforeUnmount(() => {
    if (subscriptionKey) {
      unsubscribeDensities()
      subscriptionKey = ''
    }
    densityItems.value = []
  })

  return { densityItems }
}
