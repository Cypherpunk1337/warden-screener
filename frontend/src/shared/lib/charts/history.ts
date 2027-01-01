export interface ChartLogicalRangePayload {
  from: number
  to: number
  barsCount: number
}

export interface OlderLoadIntent {
  shouldLoad: boolean
  nextFrom: number | null
  missingBars: number
}

export const CANDLES_BATCH_SIZE = 1000
export const RECONNECT_BACKFILL_CANDLES = 10
export const LEFT_EDGE_LOAD_THRESHOLD_RATIO = 0.1
export const OLDER_CANDLES_REQUEST_COOLDOWN_MS = 500
export const OLDER_CANDLES_CHAIN_DELAY_MS = 150

export const resolveVisibleEmptyBars = (payload: ChartLogicalRangePayload): number => {
  if (!Number.isFinite(payload.from) || !Number.isFinite(payload.to)) {
    return 0
  }
  return Math.max(0, Math.min(0, payload.to) - payload.from)
}

export const resolveOlderLoadIntent = (
  payload: ChartLogicalRangePayload,
  previousFrom: number | null,
  thresholdRatio = LEFT_EDGE_LOAD_THRESHOLD_RATIO,
): OlderLoadIntent => {
  if (!Number.isFinite(payload.from) || !Number.isFinite(payload.to) || payload.barsCount <= 0) {
    return { shouldLoad: false, nextFrom: previousFrom, missingBars: 0 }
  }

  const nextFrom = payload.from
  const emptyBars = resolveVisibleEmptyBars(payload)
  if (emptyBars > 0) {
    return { shouldLoad: true, nextFrom, missingBars: Math.ceil(emptyBars) }
  }

  if (previousFrom === null) {
    return { shouldLoad: false, nextFrom, missingBars: 0 }
  }

  const movedLeft = payload.from < previousFrom - 0.25
  if (!movedLeft) {
    return { shouldLoad: false, nextFrom, missingBars: 0 }
  }

  const leftThreshold = payload.barsCount * thresholdRatio
  return { shouldLoad: payload.from <= leftThreshold, nextFrom, missingBars: 0 }
}

export const resolveOlderRequestLimit = (missingBars: number): number =>
  Math.max(CANDLES_BATCH_SIZE, Math.ceil(missingBars))
