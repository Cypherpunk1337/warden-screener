import type { LineStyle, UTCTimestamp } from 'lightweight-charts'

export interface LevelLineInput {
  breakout: boolean
  price: number
  levelTime: number
  breakoutTime?: number | null
  rightEdge: number
}

const LEVEL_ACTIVE_COLOR = 'rgba(226, 232, 240, 0.82)'
const LEVEL_BROKEN_COLOR = 'rgba(148, 163, 184, 0.38)'
const LINE_STYLE_SOLID: LineStyle = 0
const LINE_STYLE_DASHED: LineStyle = 2

export const getLevelLineSeriesOptions = (breakout: boolean) => ({
  color: breakout ? LEVEL_BROKEN_COLOR : LEVEL_ACTIVE_COLOR,
  lineStyle: breakout ? LINE_STYLE_DASHED : LINE_STYLE_SOLID,
  lineWidth: 1 as const,
  priceLineVisible: false,
  lastValueVisible: false,
  crosshairMarkerVisible: false,
})

export const getLevelLineSeriesData = (input: LevelLineInput) => {
  const rawLevelTime = Number(input.levelTime)
  const rawRightEdge = Number(input.rightEdge)
  const levelTime = Number.isFinite(rawLevelTime) && rawLevelTime > 0 ? rawLevelTime : rawRightEdge
  const rightEdge = Number.isFinite(rawRightEdge) && rawRightEdge > 0 ? rawRightEdge : levelTime
  const clampedLevelTime = Math.min(levelTime, rightEdge)
  const rawEnd = input.breakout ? (input.breakoutTime ?? rightEdge) : rightEdge
  const endTime = rawEnd > clampedLevelTime ? rawEnd : clampedLevelTime + 1

  return [
    { time: clampedLevelTime as UTCTimestamp, value: input.price },
    { time: endTime as UTCTimestamp, value: input.price },
  ]
}

export const toUnixSeconds = (value: string | null | undefined): number | null => {
  if (typeof value !== 'string' || value.trim().length === 0) {
    return null
  }
  const parsed = Date.parse(value)
  if (Number.isNaN(parsed)) {
    return null
  }
  return Math.floor(parsed / 1000)
}
