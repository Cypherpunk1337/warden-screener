import type { ScalpingImpulseKind } from './scalping/useScalpingImpulseSettings'

export const SERVER_IMPULSE_MIN_PERCENT: Record<ScalpingImpulseKind, number> = {
  sec1: 1,
  min1: 5,
  min5: 10,
  bigtrade: 0,
}

export const serverImpulseMinPercent = (kind: string): number => {
  if (kind === 'min1' || kind === '1m' || kind === 'impulse:1m') return SERVER_IMPULSE_MIN_PERCENT.min1
  if (kind === 'min5' || kind === '5m' || kind === 'impulse:5m') return SERVER_IMPULSE_MIN_PERCENT.min5
  return SERVER_IMPULSE_MIN_PERCENT.sec1
}
