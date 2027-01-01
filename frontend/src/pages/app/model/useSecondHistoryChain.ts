import { onBeforeUnmount } from 'vue'
import {
  OLDER_CANDLES_CHAIN_DELAY_MS,
  resolveOlderLoadIntent,
  resolveVisibleEmptyBars,
  type ChartLogicalRangePayload,
} from '@/shared/lib/charts/history'

const MAX_CHAIN_STEPS = 5

interface Params {
  canLoadMore: () => boolean
  isLoading: () => boolean
  loadMore: () => Promise<void>
}

export const useSecondHistoryChain = ({ canLoadMore, isLoading, loadMore }: Params) => {
  let previousFrom: number | null = null
  let lastPayload: ChartLogicalRangePayload | null = null
  let chainTimer: ReturnType<typeof setTimeout> | null = null
  let chainStep = 0

  const clearChain = (): void => {
    if (chainTimer !== null) {
      clearTimeout(chainTimer)
      chainTimer = null
    }
  }

  const scheduleChain = (): void => {
    clearChain()
    if (chainStep >= MAX_CHAIN_STEPS) return
    if (!canLoadMore()) return
    chainTimer = setTimeout(() => {
      chainTimer = null
      if (lastPayload === null) return
      if (resolveVisibleEmptyBars(lastPayload) <= 0) return
      chainStep += 1
      void loadOlder()
    }, OLDER_CANDLES_CHAIN_DELAY_MS)
  }

  const loadOlder = async (): Promise<void> => {
    if (isLoading() || !canLoadMore()) return
    await loadMore()
    scheduleChain()
  }

  const onLogicalRangeChange = (payload: ChartLogicalRangePayload): void => {
    lastPayload = payload
    const intent = resolveOlderLoadIntent(payload, previousFrom)
    previousFrom = intent.nextFrom
    if (!intent.shouldLoad) return
    chainStep = 0
    void loadOlder()
  }

  const reset = (): void => {
    clearChain()
    previousFrom = null
    lastPayload = null
    chainStep = 0
  }

  onBeforeUnmount(clearChain)

  return {
    onLogicalRangeChange,
    reset,
  }
}
