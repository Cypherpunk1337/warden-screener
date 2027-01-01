import { buildSpeechParts, formatSpeechCoin, formatSpeechExchange, formatSpeechVolume, pluralize } from './speechTemplate'
import { SCALPING_EXCHANGE_LABELS } from './mock'
import { algoTypeLabel, type ScalpingAlgoSeries } from './useScalpingAlgo'

export const ALGO_SPEECH_PLACEHOLDERS = ['algo', 'coin', 'side', 'volume', 'interval', 'prints', 'exchange'] as const

const formatSpeechInterval = (seconds: number): string => {
  const rounded = Math.max(1, Math.round(seconds))
  return `${rounded} ${pluralize(rounded, ['секунда', 'секунды', 'секунд'])}`
}

const buildValues = (series: ScalpingAlgoSeries): Record<string, string> => ({
  algo: algoTypeLabel(series.side, series.pattern),
  coin: formatSpeechCoin(series.baseAsset),
  side: series.side === 'sell' ? 'продажа' : 'покупка',
  volume: formatSpeechVolume(series.avgNotional),
  interval: formatSpeechInterval(series.intervalSec),
  prints: `${series.printsCount} ${pluralize(series.printsCount, ['сделка', 'сделки', 'сделок'])}`,
  exchange: formatSpeechExchange(SCALPING_EXCHANGE_LABELS[series.exchange] ?? series.exchange, series.marketType),
})

export const buildAlgoSpeechParts = (series: ScalpingAlgoSeries, template: string): string[] =>
  buildSpeechParts(template, buildValues(series), ALGO_SPEECH_PLACEHOLDERS)

export const buildAlgoSpeechText = (series: ScalpingAlgoSeries, template: string): string =>
  buildAlgoSpeechParts(series, template).join(' ')

const SAMPLE_SERIES: ScalpingAlgoSeries = {
  id: 'sample',
  pattern: 'p',
  symbol: 'IPUSDT',
  baseAsset: 'IP',
  exchange: 'bybit',
  marketType: 'spot',
  side: 'buy',
  intervalSec: 3,
  avgNotional: 11_000,
  totalNotional: 55_000,
  printsCount: 5,
  movePct: 0.4,
  startedAt: 0,
  detectedAt: 0,
  lastPrintAt: 0,
  active: true,
  prints: [],
}

export const buildAlgoSpeechSampleParts = (template: string): string[] =>
  buildAlgoSpeechParts(SAMPLE_SERIES, template)

export const buildAlgoSpeechSample = (template: string): string =>
  buildAlgoSpeechText(SAMPLE_SERIES, template)
