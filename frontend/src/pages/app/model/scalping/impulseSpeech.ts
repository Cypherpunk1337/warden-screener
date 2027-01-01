import { SCALPING_EXCHANGE_LABELS, type ScalpingEventRow } from './mock'
import { buildSpeechParts, formatSpeechCoin, formatSpeechExchange, truncateToTenth } from './speechTemplate'

export const IMPULSE_SPEECH_PLACEHOLDERS = ['coin', 'sign', 'percent', 'direction', 'tf', 'exchange'] as const

const formatSpeechPercent = (value: number): string => `${truncateToTenth(value)}%`

const buildValues = (row: ScalpingEventRow): Record<string, string> => {
  const percent = row.percentValue
  const isDown = percent === undefined ? row.accent === 'down' : percent < 0
  return {
    coin: formatSpeechCoin(row.symbol),
    sign: isDown ? 'минус' : 'плюс',
    percent: formatSpeechPercent(percent ?? 0),
    direction: isDown ? 'шорт' : 'лонг',
    tf: row.type,
    exchange: formatSpeechExchange(SCALPING_EXCHANGE_LABELS[row.exchange] ?? row.exchange, row.market),
  }
}

export const buildImpulseSpeechParts = (row: ScalpingEventRow, template: string): string[] =>
  buildSpeechParts(template, buildValues(row), IMPULSE_SPEECH_PLACEHOLDERS)

export const buildImpulseSpeechText = (row: ScalpingEventRow, template: string): string =>
  buildImpulseSpeechParts(row, template).join(' ')

const SAMPLE_ROW: ScalpingEventRow = {
  id: 'sample',
  exchange: 'binance',
  market: 'F',
  time: '00:00:00',
  symbol: 'BLUAI',
  type: '1сек',
  descriptor: '',
  value: '+2.07%',
  accent: 'up',
  percentValue: 2.07,
  kind: 'sec1',
}

export const buildImpulseSpeechSampleParts = (template: string): string[] =>
  buildImpulseSpeechParts(SAMPLE_ROW, template)

export const buildImpulseSpeechSample = (template: string): string =>
  buildImpulseSpeechText(SAMPLE_ROW, template)
