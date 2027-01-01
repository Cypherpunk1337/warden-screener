import { computed, inject } from 'vue'
import type { ComputedRef, Ref } from 'vue'
import { GlobalChartSettingsKey, type GlobalChartSettings } from './useGlobalChartSettings'
import type { WidgetInstance } from './useWorkspaces'

export type ChartSettingField = keyof GlobalChartSettings

export interface WidgetOverrides {
  showVolume24h?: boolean
  showChange24h?: boolean
  showNatr?: boolean
  showNatr1m30?: boolean
  showNatr5m14?: boolean
  showRange5m?: boolean
  showCorrelation?: boolean
  showTradesCount?: boolean
  showMarketLevels?: boolean
  showTrendLines?: boolean
  showFunding?: boolean
  showDensities?: boolean
  showImpulses?: boolean
  showTwap?: boolean
  showDrawings?: boolean
  showCandleVolume?: boolean
  showVatagaButton?: boolean
  showTigerTradeButton?: boolean
}

export interface EffectiveChartSettings {
  showVolume24h: ComputedRef<boolean>
  showChange24h: ComputedRef<boolean>
  showNatr: ComputedRef<boolean>
  showNatr1m30: ComputedRef<boolean>
  showNatr5m14: ComputedRef<boolean>
  showRange5m: ComputedRef<boolean>
  showCorrelation: ComputedRef<boolean>
  showTradesCount: ComputedRef<boolean>
  showMarketLevels: ComputedRef<boolean>
  showTrendLines: ComputedRef<boolean>
  showFunding: ComputedRef<boolean>
  showDensities: ComputedRef<boolean>
  showImpulses: ComputedRef<boolean>
  showTwap: ComputedRef<boolean>
  showDrawings: ComputedRef<boolean>
  showCandleVolume: ComputedRef<boolean>
  showVatagaButton: ComputedRef<boolean>
  showTigerTradeButton: ComputedRef<boolean>
  isOverridden: (field: ChartSettingField) => boolean
  setOverride: (field: ChartSettingField, value: boolean | null) => void
}

const readOverrides = (widget: WidgetInstance): WidgetOverrides => {
  const raw = widget.config?.overrides
  if (!raw || typeof raw !== 'object') return {}
  return raw as WidgetOverrides
}

export const useEffectiveChartSettings = (
  widget: Ref<WidgetInstance>,
  emitConfigPatch: (patch: Record<string, unknown>) => void,
): EffectiveChartSettings => {
  const global = inject<GlobalChartSettings | null>(GlobalChartSettingsKey, null)
  if (!global) {
    throw new Error('GlobalChartSettings not provided')
  }

  const effective = (field: ChartSettingField): ComputedRef<boolean> =>
    computed(() => {
      const v = readOverrides(widget.value)[field]
      return typeof v === 'boolean' ? v : global[field].value
    })

  const isOverridden = (field: ChartSettingField): boolean =>
    typeof readOverrides(widget.value)[field] === 'boolean'

  const setOverride = (field: ChartSettingField, value: boolean | null): void => {
    const next: WidgetOverrides = { ...readOverrides(widget.value) }
    if (value === null) {
      delete next[field]
    } else {
      next[field] = value
    }
    emitConfigPatch({ overrides: next })
  }

  return {
    showVolume24h: effective('showVolume24h'),
    showChange24h: effective('showChange24h'),
    showNatr: effective('showNatr'),
    showNatr1m30: effective('showNatr1m30'),
    showNatr5m14: effective('showNatr5m14'),
    showRange5m: effective('showRange5m'),
    showCorrelation: effective('showCorrelation'),
    showTradesCount: effective('showTradesCount'),
    showMarketLevels: effective('showMarketLevels'),
    showTrendLines: effective('showTrendLines'),
    showFunding: effective('showFunding'),
    showDensities: effective('showDensities'),
    showImpulses: effective('showImpulses'),
    showTwap: effective('showTwap'),
    showDrawings: effective('showDrawings'),
    showCandleVolume: effective('showCandleVolume'),
    showVatagaButton: effective('showVatagaButton'),
    showTigerTradeButton: effective('showTigerTradeButton'),
    isOverridden,
    setOverride,
  }
}
