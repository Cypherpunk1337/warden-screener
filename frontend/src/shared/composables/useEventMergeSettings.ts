import { reactive } from 'vue'
import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'

export type MergeExchange = 'binance_futures' | 'bybit_linear' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures'

export interface EventMergeSettings {
  enabled: boolean
  primary_exchange: MergeExchange
  window_sec: number
}

const STORAGE_KEY = 'EventMergeSettings'

const EXCHANGES: MergeExchange[] = ['binance_futures', 'bybit_linear', 'okx_swap', 'binance_spot', 'bybit_spot', 'okx_spot', 'gate_futures', 'gate_spot', 'aster_futures', 'aster_spot', 'bitget_futures', 'bitget_spot', 'kucoin_futures', 'kucoin_spot', 'hyperliquid_futures']

const DEFAULT_PRIMARY: MergeExchange = 'binance_futures'
const DEFAULT_WINDOW_SEC = 1

const createDefaults = (): EventMergeSettings => ({
  enabled: true,
  primary_exchange: DEFAULT_PRIMARY,
  window_sec: DEFAULT_WINDOW_SEC,
})

const parse = (raw: unknown): EventMergeSettings => {
  try {
    if (!raw || typeof raw !== 'object') return createDefaults()
    const parsed = raw as Partial<EventMergeSettings>
    const defaults = createDefaults()
    const windowSec = Number(parsed.window_sec)
    return {
      enabled: typeof parsed.enabled === 'boolean' ? parsed.enabled : defaults.enabled,
      primary_exchange: EXCHANGES.includes(parsed.primary_exchange as MergeExchange)
        ? parsed.primary_exchange as MergeExchange
        : defaults.primary_exchange,
      window_sec: Number.isFinite(windowSec) && windowSec > 0 ? windowSec : defaults.window_sec,
    }
  } catch {
    return createDefaults()
  }
}

const state = syncedReactive<EventMergeSettings>({ name: 'eventMerge', legacyKey: STORAGE_KEY, parse })

const createDraft = (): EventMergeSettings => recordDraftOrigin('eventMerge', reactive({ ...state }))

const commitDraft = (draft: EventMergeSettings): void => commitSectionDraft('eventMerge', draft, () => {
  state.enabled = draft.enabled
  state.primary_exchange = draft.primary_exchange
  state.window_sec = draft.window_sec
})

export const EXCHANGE_KEY_BY_MARKET: Record<string, MergeExchange> = {
  'binance:futures': 'binance_futures',
  'bybit:linear': 'bybit_linear',
  'okx:swap': 'okx_swap',
  'binance:spot': 'binance_spot',
  'bybit:spot': 'bybit_spot',
  'okx:spot': 'okx_spot',
  'gate:futures': 'gate_futures',
  'gate:spot': 'gate_spot',
  'aster:futures': 'aster_futures',
  'aster:spot': 'aster_spot',
  'bitget:futures': 'bitget_futures',
  'bitget:spot': 'bitget_spot',
  'kucoin:futures': 'kucoin_futures',
  'kucoin:spot': 'kucoin_spot',
  'hyperliquid:futures': 'hyperliquid_futures',
}

export const resolveMergeExchange = (exchange: string, marketType: string): MergeExchange | null =>
  EXCHANGE_KEY_BY_MARKET[`${exchange}:${marketType}`] ?? null

export const useEventMergeSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
