import type { InjectionKey, Ref } from 'vue'
import type { LevelTimeframe } from '@/shared/lib/levelTimeframes'
import type { AppSettingsSection } from './types'

export interface GlobalChartSettings {
  showVolume24h: Ref<boolean>
  showChange24h: Ref<boolean>
  showNatr: Ref<boolean>
  showNatr1m30: Ref<boolean>
  showNatr5m14: Ref<boolean>
  showRange5m: Ref<boolean>
  showCorrelation: Ref<boolean>
  showTradesCount: Ref<boolean>
  showMarketLevels: Ref<boolean>
  showTrendLines: Ref<boolean>
  showFunding: Ref<boolean>
  showDensities: Ref<boolean>
  showImpulses: Ref<boolean>
  showTwap: Ref<boolean>
  showDrawings: Ref<boolean>
  showCandleVolume: Ref<boolean>
  showVatagaButton: Ref<boolean>
  showTigerTradeButton: Ref<boolean>
}

export const GlobalChartSettingsKey: InjectionKey<GlobalChartSettings> = Symbol('GlobalChartSettings')

export const TigerTradeLinkGroupKey: InjectionKey<Ref<string>> = Symbol('TigerTradeLinkGroup')

export const MarketLevelTimeframesKey: InjectionKey<Ref<LevelTimeframe[]>> = Symbol('MarketLevelTimeframes')

export const BreakoutLevelTimeframesKey: InjectionKey<Ref<LevelTimeframe[]>> = Symbol('BreakoutLevelTimeframes')

export const OpenAppSettingsKey: InjectionKey<(section: AppSettingsSection) => void> = Symbol('OpenAppSettings')
