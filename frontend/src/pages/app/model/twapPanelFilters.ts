import { syncedReactive } from '@/shared/settings'

export interface TwapPanelFilters {
  minNotional: number
  maxMinutes: number
}

const nonNegative = (value: unknown): number => Math.max(0, Number(value) || 0)

const parse = (raw: unknown): TwapPanelFilters => {
  const source = typeof raw === 'object' && raw !== null ? (raw as { minNotional?: unknown; maxMinutes?: unknown }) : {}
  return { minNotional: nonNegative(source.minNotional), maxMinutes: nonNegative(source.maxMinutes) }
}

export const twapPanelFilters = syncedReactive<TwapPanelFilters>({ name: 'twapPanel', legacyKey: 'twap_panel_filters_v2', parse })
