import type { ScalpingTwapRow } from './mock'
import { buildSpeechParts, formatSpeechCoin, pluralize } from './speechTemplate'

export const TWAP_SPEECH_PLACEHOLDERS = ['coin', 'side', 'volume', 'duration', 'progress'] as const

const VOLUME_UNITS: { threshold: number; forms: [string, string, string] }[] = [
  { threshold: 1_000_000_000, forms: ['миллиард', 'миллиарда', 'миллиардов'] },
  { threshold: 1_000_000, forms: ['миллион', 'миллиона', 'миллионов'] },
  { threshold: 1_000, forms: ['тысяча', 'тысячи', 'тысяч'] },
]

const formatSpeechVolume = (value: number): string => {
  const amount = Math.abs(value)
  for (const unit of VOLUME_UNITS) {
    if (amount < unit.threshold) continue
    const scaled = Math.floor(amount / unit.threshold)
    return `${scaled} ${pluralize(scaled, unit.forms)}`
  }
  const rounded = Math.round(amount)
  return `${rounded} ${pluralize(rounded, ['доллар', 'доллара', 'долларов'])}`
}

const formatSpeechDuration = (minutes: number): string => {
  if (minutes < 60) return `${minutes} ${pluralize(minutes, ['минута', 'минуты', 'минут'])}`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) {
    const restMinutes = minutes % 60
    const head = `${hours} ${pluralize(hours, ['час', 'часа', 'часов'])}`
    if (restMinutes === 0) return head
    return `${head} ${restMinutes} ${pluralize(restMinutes, ['минута', 'минуты', 'минут'])}`
  }
  const days = Math.floor(hours / 24)
  const restHours = hours % 24
  const head = `${days} ${pluralize(days, ['день', 'дня', 'дней'])}`
  if (restHours === 0) return head
  return `${head} ${restHours} ${pluralize(restHours, ['час', 'часа', 'часов'])}`
}

const buildValues = (row: ScalpingTwapRow): Record<string, string> => ({
  coin: formatSpeechCoin(row.symbol),
  side: row.side === 'sell' ? 'продажа' : 'покупка',
  volume: formatSpeechVolume(row.notional),
  duration: formatSpeechDuration(row.minutes),
  progress: `${Math.round(row.progressPercent)}%`,
})

export const buildTwapSpeechParts = (row: ScalpingTwapRow, template: string): string[] =>
  buildSpeechParts(template, buildValues(row), TWAP_SPEECH_PLACEHOLDERS)

export const buildTwapSpeechText = (row: ScalpingTwapRow, template: string): string =>
  buildTwapSpeechParts(row, template).join(' ')

const SAMPLE_ROW: ScalpingTwapRow = {
  id: 'sample',
  twapId: 0,
  symbol: 'HYPE',
  side: 'buy',
  notional: 2_240_000,
  executedNotional: 560_000,
  progressPercent: 25,
  minutes: 180,
  startedAt: 0,
  detectedAt: 0,
  avgPrice: null,
  randomize: false,
  reduceOnly: false,
}

export const buildTwapSpeechSampleParts = (template: string): string[] =>
  buildTwapSpeechParts(SAMPLE_ROW, template)

export const buildTwapSpeechSample = (template: string): string =>
  buildTwapSpeechText(SAMPLE_ROW, template)
