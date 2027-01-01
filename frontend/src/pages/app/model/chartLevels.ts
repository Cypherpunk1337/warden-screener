import { apiClient, type ChartLevel, type LevelSide } from '@/shared/api'
import { toUnixSeconds } from '@/shared/lib/charts/levels'
import { LEVEL_TIMEFRAMES } from '@/shared/lib/levelTimeframes'
import { isSetupLevel } from '@/shared/lib/setup'

export const fetchLevelsForTimeframes = async (
  exchange: string,
  marketType: string,
  symbol: string,
  limit: number,
  timeframes: readonly string[],
): Promise<ChartLevel[]> => {
  const perTimeframe = await Promise.all(
    timeframes.map((timeframe) =>
      apiClient
        .getLevels(exchange, marketType, { symbol, limit, timeframe })
        .catch(() => [] as ChartLevel[]),
    ),
  )
  return perTimeframe.flat()
}

export interface ChartLevelPoint {
  timeframe: string
  tolerancePct: number
  side: LevelSide
  breakout: boolean
  price: number
  levelTime: number
  breakoutTime: number | null
  touchCount: number
  touchTimes: number[]
  setup: boolean
}

export const toChartLevelPoint = (item: ChartLevel): ChartLevelPoint | null => {
  const levelTime = toUnixSeconds(item.level_timestamp)
  const price = Number(item.price)
  if (levelTime === null || !Number.isFinite(price) || price <= 0) {
    return null
  }

  const rawBreakoutTime = toUnixSeconds(item.breakout_timestamp)
  const breakoutTime = rawBreakoutTime === null ? null : Math.max(rawBreakoutTime, levelTime)

  const breakout = Boolean(item.breakout)
  const touchCount = Number.isFinite(item.touch_count) ? item.touch_count : 0
  const touchTimes: number[] = []
  for (const touch of item.touches ?? []) {
    const time = toUnixSeconds(touch.candle_open_time)
    if (time !== null) touchTimes.push(time)
  }

  return {
    timeframe: item.timeframe,
    tolerancePct: Number.isFinite(item.tolerance_pct) ? item.tolerance_pct : 0,
    side: item.side,
    breakout,
    price,
    levelTime,
    breakoutTime,
    touchCount,
    touchTimes,
    setup: isSetupLevel(breakout, touchCount),
  }
}

const timeframeRank = (timeframe: string): number => {
  const index = (LEVEL_TIMEFRAMES as readonly string[]).indexOf(timeframe)
  return index === -1 ? -1 : index
}

const MAX_COVER_TOLERANCE_PCT = 5

const isCoveredByHigherTimeframe = (
  item: ChartLevelPoint,
  higherByRank: Map<number, ChartLevelPoint[]>,
  rank: number,
): boolean => {
  if (item.tolerancePct <= 0) return false
  for (const [otherRank, sorted] of higherByRank) {
    if (otherRank <= rank) continue
    const windowSize = item.price * MAX_COVER_TOLERANCE_PCT / 100
    let low = 0
    let high = sorted.length
    while (low < high) {
      const mid = (low + high) >> 1
      if (sorted[mid]!.price < item.price - windowSize) {
        low = mid + 1
      } else {
        high = mid
      }
    }
    for (let i = low; i < sorted.length; i += 1) {
      const other = sorted[i]!
      if (other.price > item.price + windowSize) break
      if (other.breakout !== item.breakout) continue
      if (other.tolerancePct <= 0 || other.price <= 0) continue
      const tolerance = Math.min(item.tolerancePct, other.tolerancePct)
      if (Math.abs(item.price - other.price) / other.price * 100 <= tolerance) {
        return true
      }
    }
  }
  return false
}

export const normalizeChartLevelPoints = (items: ChartLevelPoint[]): ChartLevelPoint[] => {
  const map = new Map<string, ChartLevelPoint>()
  items.forEach((item) => {
    if (!Number.isFinite(item.levelTime) || item.levelTime <= 0) {
      return
    }
    if (!Number.isFinite(item.price) || item.price <= 0) {
      return
    }
    const key = `${item.timeframe}:${item.levelTime}:${item.price}:${item.breakout}:${item.breakoutTime ?? 'null'}`
    map.set(key, item)
  })
  const unique = Array.from(map.values())
  const byRank = new Map<number, ChartLevelPoint[]>()
  for (const item of unique) {
    const rank = timeframeRank(item.timeframe)
    if (rank === -1) continue
    const bucket = byRank.get(rank)
    if (bucket) {
      bucket.push(item)
    } else {
      byRank.set(rank, [item])
    }
  }
  for (const bucket of byRank.values()) {
    bucket.sort((left, right) => left.price - right.price)
  }
  const visible = unique.filter((item) =>
    !isCoveredByHigherTimeframe(item, byRank, timeframeRank(item.timeframe)))
  return visible.sort((left, right) => {
    if (left.levelTime === right.levelTime) {
      return left.price - right.price
    }
    return left.levelTime - right.levelTime
  })
}
