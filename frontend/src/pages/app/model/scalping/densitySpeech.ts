import type { DensityEventItem } from '@/shared/api/types'
import { DENSITY_CLASS_LABELS, DENSITY_CLUSTER_CLASS_LABELS } from '../density/settings'
import { SCALPING_EXCHANGE_LABELS } from './mock'
import { buildSpeechParts, formatSpeechCoin, formatSpeechExchange, formatSpeechVolume, truncateToTenth } from './speechTemplate'
import type { ScalpingDensityEvent } from './useScalpingDensities'
import type { ScalpingDensityRuleKey } from './useScalpingDensitySettings'

export const DENSITY_SPEECH_PLACEHOLDERS = ['event', 'class', 'coin', 'side', 'volume', 'distance', 'exchange'] as const

const EVENT_WORDS: Record<ScalpingDensityRuleKey, string> = {
  appeared: 'плотность',
  cluster: 'завал',
  approach: 'подход',
  erosion: 'разъедание',
}

const buildValues = (event: ScalpingDensityEvent): Record<string, string> => {
  const item = event.item
  return {
    event: EVENT_WORDS[event.rule],
    class: (event.rule === 'cluster' ? DENSITY_CLUSTER_CLASS_LABELS : DENSITY_CLASS_LABELS)[item.size_class ?? 'small'].toLowerCase(),
    coin: formatSpeechCoin(item.base_asset.toUpperCase()),
    side: item.side === 'bid' ? 'покупка' : 'продажа',
    volume: formatSpeechVolume(item.volume_usdt),
    distance: `${truncateToTenth(Math.abs(item.distance_percent))}%`,
    exchange: formatSpeechExchange(SCALPING_EXCHANGE_LABELS[item.exchange] ?? item.exchange, item.market_type),
  }
}

export const buildDensitySpeechParts = (event: ScalpingDensityEvent, template: string): string[] =>
  buildSpeechParts(template, buildValues(event), DENSITY_SPEECH_PLACEHOLDERS)

const SAMPLE_ITEM: DensityEventItem = {
  exchange: 'binance',
  market_type: 'futures',
  symbol: 'ASTERUSDT',
  base_asset: 'ASTER',
  side: 'ask',
  price: 0.794,
  volume_usdt: 206_000,
  base_size: 0,
  size_class: 'large',
  crossed_1x_at: 0,
  mid_price: 0.7925,
  distance_percent: 0.19,
}

const SAMPLE_EVENT: ScalpingDensityEvent = {
  id: 'sample',
  rule: 'appeared',
  item: SAMPLE_ITEM,
  receivedAt: 0,
}

export const buildDensitySpeechSampleParts = (template: string): string[] =>
  buildDensitySpeechParts(SAMPLE_EVENT, template)

export const buildDensitySpeechSample = (template: string): string =>
  buildDensitySpeechSampleParts(template).join(' ')
