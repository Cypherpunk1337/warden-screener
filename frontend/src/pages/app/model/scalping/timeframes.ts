import type { Timeframe } from '../state'

export const SCALPING_TIMEFRAMES: readonly Timeframe[] = ['1s', '5s', '15s', '1m', '5m', '15m', '1h', '2h', '4h', '1d']


export const isScalpingTimeframe = (value: unknown): value is Timeframe =>
  typeof value === 'string' && SCALPING_TIMEFRAMES.includes(value as Timeframe)

export const SCALPING_TIMEFRAME_SECONDS: Record<Timeframe, number> = {
  '1s': 1,
  '5s': 5,
  '15s': 15,
  '1m': 60,
  '5m': 300,
  '15m': 900,
  '1h': 3600,
  '2h': 7200,
  '4h': 14400,
  '1d': 86400,
}
