import type { InjectionKey, Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import type { BaseAssetInfo, DensityMode } from '@/shared/api/types'
import type { DensitySettings } from './settings'
import type { LegacyDensitySettings } from './legacySettings'
import type { DensityView } from './view'

export interface DensityOpenPayload {
  baseAsset: string
  sourceExchange: string
  sourceMarketType: string
  sourceSymbol: string
}

export interface DensityWorkspaceContext {
  mode: Ref<DensityMode>
  globalSettings: Ref<DensitySettings>
  globalLegacySettings: Ref<LegacyDensitySettings>
  globalView: Ref<DensityView>
  serverBaseSizes: Ref<Map<string, number>>
  serverDefaultBaseSize: Ref<number>
  baseAssets: Ref<BaseAssetInfo[]>
  resolveChartTarget: (payload: DensityOpenPayload) => { exchange: Exchange; symbol: string } | null
  openTigerTrade: (payload: DensityOpenPayload) => void
  openVataga: (payload: DensityOpenPayload) => void
}

export const widgetDensityMode = (config: Record<string, unknown> | undefined, fallback: DensityMode): DensityMode => {
  const raw = config?.densityMode
  return raw === 'legacy' || raw === 'v2' ? raw : fallback
}

export const DensityWorkspaceContextKey: InjectionKey<DensityWorkspaceContext> = Symbol('densityWorkspaceContext')
