import type { Exchange } from '@/shared/api'

export interface AppGridItem {
  exchange: Exchange
  symbol: string
  baseAsset: string
  volumeUsd: number
  change24hPercent: number
  natr: number | null
  natr1m30: number | null
  natr5m14: number | null
  range5m: number | null
  correlation: number | null
  tradeCount24h: number | null
  tickSize: string | null
  updatedAtLabel: string
}

export type AppSettingsSection = 'chart' | 'indicators' | 'symbol_list' | 'densities' | 'notifications' | 'custom_alerts' | 'hotkeys' | 'telegram'

export type ChartMetricKey = 'change24h' | 'natr' | 'natr1m30' | 'natr5m14' | 'range5m' | 'correlation' | 'tradesCount' | 'volume24h'
