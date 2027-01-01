export const LEVEL_TIMEFRAMES = ['1m', '1h', '4h', '1d'] as const

export type LevelTimeframe = (typeof LEVEL_TIMEFRAMES)[number]

export const isLevelTimeframe = (value: string): value is LevelTimeframe =>
  (LEVEL_TIMEFRAMES as readonly string[]).includes(value)

export const normalizeLevelTimeframes = (value: unknown): LevelTimeframe[] | null => {
  if (!Array.isArray(value)) {
    return null
  }
  const selected = new Set<string>()
  for (const item of value) {
    if (typeof item === 'string' && isLevelTimeframe(item)) {
      selected.add(item)
    }
  }
  return LEVEL_TIMEFRAMES.filter((timeframe) => selected.has(timeframe))
}

export const levelTimeframeSeconds = (timeframe: string): number => {
  const value = Number(timeframe.slice(0, -1))
  if (!Number.isFinite(value) || value < 1) return 0
  switch (timeframe.slice(-1)) {
    case 'm':
      return value * 60
    case 'h':
      return value * 3600
    case 'd':
      return value * 86400
    default:
      return 0
  }
}
