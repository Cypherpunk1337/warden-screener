<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { XMarkIcon } from '@heroicons/vue/24/outline'
import { UiTermIconButton, UiTermMultiSelect, type UiTermMultiSelectOption } from '@/shared/ui/terminal'
import { useIsMobile } from '@/shared/composables/useIsMobile'
import type { Exchange } from '@/shared/api'
import { commitDraftSession, openDraftSession } from '@/shared/settings'
import type { DensityNotificationSettings } from '@/shared/composables/useDensityNotificationSettings'
import type { ImpulseNotificationSettings } from '@/shared/composables/useImpulseNotificationSettings'
import { BIG_TRADE_MIN_NOTIONAL_USD, type BigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import type { TwapNotificationSettings } from '@/shared/composables/useTwapNotificationSettings'
import type { UptickNotificationSettings } from '@/shared/composables/useUptickNotificationSettings'
import type { AlertPreferences, TgChartPreference, TgChartSection } from '@/shared/api/types'
import type { NotificationSoundSettings, NotificationSoundType } from '@/shared/composables'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import { LEVEL_TIMEFRAMES, type LevelTimeframe } from '@/shared/lib/levelTimeframes'
import type { DensitySettings } from '../model/density/settings'
import type { LegacyDensitySettings } from '../model/density/legacySettings'
import type { BaseAssetInfo, DensityMode } from '@/shared/api/types'
import type { AppSettingsSection, ChartMetricKey } from '../model/types'
import { GRID_MAX_DIM, type GridSize } from '../model/state'
import AppSettingsTelegramSection from './AppSettingsTelegramSection.vue'
import AppSettingsBlacklist from './AppSettingsBlacklist.vue'
import AppSettingsGridPicker from './AppSettingsGridPicker.vue'
import AppSettingsDensitiesSection from './AppSettingsDensitiesSection.vue'
import AppSettingsDensitiesLegacySection from './AppSettingsDensitiesLegacySection.vue'
import AppSettingsDensityModeSwitch from './AppSettingsDensityModeSwitch.vue'
import AppSettingsCustomAlertsSection from './AppSettingsCustomAlertsSection.vue'
import AppSettingsNotificationsSection from './AppSettingsNotificationsSection.vue'
import AppSettingsHotkeysSection from './AppSettingsHotkeysSection.vue'
import LinkGroupPicker from './LinkGroupPicker.vue'
import {
  SIDEBAR_WEIGHT_KEYS,
  SIDEBAR_WEIGHT_LABELS,
  SIDEBAR_WEIGHT_OPS,
  SIDEBAR_WEIGHT_OP_SYMBOLS,
  DEFAULT_SIDEBAR_WEIGHT_COLOR,
  formatWeightValue,
  useSidebarWeights,
  type WeightedColumnKey,
} from '../model/useSidebarWeights'
import { SIDEBAR_FILTER_RANGES } from '../model/useSidebarFilters'
import SidebarRangeSlider from './SidebarRangeSlider.vue'
import {
  DEFAULT_CHART_APPEARANCE,
  useChartAppearance,
  type ChartAppearance,
} from '@/shared/lib/charts/appearance'
import {
  clampChartLayoutValue,
  useChartLayout,
  type ChartLayoutSettings,
} from '@/shared/lib/charts/layout'

const CANDLE_COLOR_ROWS: { label: string; up: keyof ChartAppearance; down: keyof ChartAppearance }[] = [
  { label: 'Цвет тела', up: 'upColor', down: 'downColor' },
  { label: 'Цвет тени', up: 'wickUpColor', down: 'wickDownColor' },
  { label: 'Цвет границы', up: 'borderUpColor', down: 'borderDownColor' },
  { label: 'Цвет линии цены', up: 'priceLineUpColor', down: 'priceLineDownColor' },
]

interface Props {
  isOpen: boolean
  activeSettingsSection: AppSettingsSection
  activeToolbarExchange: Exchange
  exchangeOptions: Exchange[]
  getExchangeLabel: (value: Exchange) => string
  getExchangeLogo: (value: Exchange) => string
  gridSizeDraft: GridSize
  areImpulseSettingsDisabled: boolean
  showImpulses: boolean
  showTwaps: boolean
  showDensities: boolean
  minImpulseVolumeInputUsd: number
  chartMarketLevelTimeframes: LevelTimeframe[]
  chartBreakoutLevelTimeframes: LevelTimeframe[]
  chartShowTrendLines: boolean
  chartShowChange24h: boolean
  chartShowNatr: boolean
  chartShowNatr1m30: boolean
  chartShowNatr5m14: boolean
  chartShowRange5m: boolean
  chartShowCorrelation: boolean
  chartShowTradesCount: boolean
  chartShowVolume24h: boolean
  isTelegramConfigured: boolean | null
  impulseNotificationSettings: ImpulseNotificationSettings
  bigTradeNotificationSettings: BigTradeNotificationSettings
  densityNotificationSettings: DensityNotificationSettings
  densityTgEnabled: boolean
  twapNotificationSettings: TwapNotificationSettings
  uptickNotificationSettings: UptickNotificationSettings
  alertPreferences: AlertPreferences
  soundNotificationSettings: NotificationSoundSettings
  isSettingsSaving: boolean
  densitySettings: DensitySettings
  legacyDensitySettings: LegacyDensitySettings
  densityMode: DensityMode
  densityBaseAssets: BaseAssetInfo[]
  densityServerBaseSizes: Map<string, number>
  densityServerDefaultBaseSize: number
  showVatagaButton: boolean
  showTigerTradeButton: boolean
  tigerTradeLinkGroup: string
  chartShowFunding: boolean
  chartShowVolume: boolean
  chartShowTradingSessions: boolean
  searchIndex: SearchableSymbolGroup[]
  blacklistDraft: string[]
}

const props = defineProps<Props>()

const isMobile = useIsMobile()

const emit = defineEmits<{
  close: []
  setSection: [section: AppSettingsSection]
  'update:gridSizeDraft': [value: GridSize]
  showImpulsesChange: [event: Event]
  showTwapsChange: [event: Event]
  showDensitiesChange: [event: Event]
  minImpulseVolumeInput: [event: Event]
  minImpulseVolumeCommit: [event: Event]
  chartMarketLevelTimeframesChange: [timeframes: LevelTimeframe[]]
  chartBreakoutLevelTimeframesChange: [timeframes: LevelTimeframe[]]
  chartMetricChange: [metric: ChartMetricKey, event: Event]
  chartShowTrendLinesChange: [event: Event]
  saveSettings: []
  impulseNotificationToggle: [group: 'aggtrade' | 'kline_1m' | 'kline_5m', exchange: 'binance_futures' | 'bybit_linear' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures', value: boolean]
  bigTradeChange: [patch: Partial<BigTradeNotificationSettings>]
  bigTradeExchangeToggle: [exchange: 'binance_futures' | 'bybit_linear' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures', value: boolean]
  aggtadeMinVolumeInput: [value: number]
  aggtradeThresholdInput: [field: 'aggtrade_min_buy_volume_usd' | 'aggtrade_min_sell_volume_usd' | 'aggtrade_min_trades', value: number]
  aggtadeMinPercentInput: [value: number]
  aggtadeSubscribedAssetsChange: [value: string[]]
  aggtadeIgnoredAssetsChange: [value: string[]]
  klineIgnoredAssetsChange: [value: string[]]
  impulseNotificationOpenTigerTradeChange: [value: boolean]
  impulseNotificationOpenVatagaChange: [value: boolean]
  impulseNotificationLinkGroupChange: [value: string]
  impulseNotificationOpenCooldownInput: [value: number]
  densityNotificationToggle: [tier: keyof DensityNotificationSettings, value: boolean]
  densityTgEnabledChange: [value: boolean]
  twapNotificationEnabledChange: [value: boolean]
  twapNotificationMinNotionalInput: [value: number]
  uptickNotificationEnabledChange: [venue: string, value: boolean]
  uptickNotificationIgnoredAssetsChange: [value: string[]]
  uptickNotificationOpenTigerTradeChange: [value: boolean]
  uptickNotificationOpenVatagaChange: [value: boolean]
  uptickNotificationLinkGroupChange: [value: string]
  uptickNotificationOpenCooldownInput: [value: number]
  alertTgEnabledChange: [value: boolean]
  alertTgChartChange: [section: TgChartSection, value: TgChartPreference]
  alertTrendTgEnabledChange: [value: boolean]
  alertTwapTgEnabledChange: [value: boolean]
  alertUptickTgEnabledChange: [value: boolean]
  alertImpulseTgEnabledChange: [group: 'aggtrade' | 'kline_1m' | 'kline_5m', value: boolean]
  soundEnabledChange: [value: boolean]
  soundVolumeChange: [value: number]
  soundSelect: [type: NotificationSoundType, soundId: string]
  saveNotificationSettings: []
  'update:densitySettings': [settings: DensitySettings]
  'update:legacyDensitySettings': [settings: LegacyDensitySettings]
  'update:densityMode': [mode: DensityMode]
  showVatagaButtonChange: [event: Event]
  showTigerTradeButtonChange: [event: Event]
  tigerTradeLinkGroupChange: [value: string]
  chartShowFundingChange: [event: Event]
  chartShowVolumeChange: [event: Event]
  chartShowTradingSessionsChange: [event: Event]
  clearAllDrawings: []
  'update:blacklistDraft': [value: string[]]
}>()

const densitySectionRef = ref<InstanceType<typeof AppSettingsDensitiesSection> | null>(null)
const legacyDensitySectionRef = ref<InstanceType<typeof AppSettingsDensitiesLegacySection> | null>(null)
const settingsChanged = ref(false)
const confirmingClose = ref(false)
const showSavedMessage = ref(false)

const selectLinkGroup = (value: string): void => {
  markDirty()
  emit('tigerTradeLinkGroupChange', value)
}
let savedMessageTimer: ReturnType<typeof setTimeout> | null = null

const markDirty = (): void => {
  settingsChanged.value = true
}

const { weights, colors, setWeight, setColor } = useSidebarWeights()

const { appearance, setAppearance } = useChartAppearance()
const appearanceDraft = reactive<ChartAppearance>({ ...appearance })
let draftSession = openDraftSession()

const syncAppearanceDraft = (): void => {
  Object.assign(appearanceDraft, appearance)
}

const onAppearanceColorChange = (key: keyof ChartAppearance, event: Event): void => {
  const target = event.target as HTMLInputElement
  if (!target.value) return
  appearanceDraft[key] = target.value
  markDirty()
}

const resetAppearanceDraft = (): void => {
  Object.assign(appearanceDraft, DEFAULT_CHART_APPEARANCE)
  markDirty()
}

const APPEARANCE_HEX_RE = /^#?[0-9a-fA-F]{6}$/

const onAppearanceHexInput = (key: keyof ChartAppearance, event: Event): void => {
  const target = event.target as HTMLInputElement
  const raw = target.value.trim()
  if (!APPEARANCE_HEX_RE.test(raw)) return
  const normalized = raw.toLowerCase()
  appearanceDraft[key] = normalized.startsWith('#') ? normalized : `#${normalized}`
  markDirty()
}

const onAppearanceHexBlur = (key: keyof ChartAppearance, event: Event): void => {
  const target = event.target as HTMLInputElement
  target.value = appearanceDraft[key]
}

const { layout, setLayout } = useChartLayout()
const layoutDraft = reactive<ChartLayoutSettings>({ ...layout })

const syncLayoutDraft = (): void => {
  Object.assign(layoutDraft, layout)
}

const LAYOUT_ROWS: Array<{ key: keyof ChartLayoutSettings; label: string; suffix: string; hint: string }> = [
  {
    key: 'scaleMarginTopPercent',
    label: 'Отступ сверху',
    suffix: '%',
    hint: 'Свободное поле над свечами, в % от высоты графика',
  },
  {
    key: 'scaleMarginBottomPercent',
    label: 'Отступ снизу',
    suffix: '%',
    hint: 'Свободное поле под свечами, в % от высоты графика',
  },
  {
    key: 'rightOffsetBars',
    label: 'Отступ от ценовой шкалы',
    suffix: 'св.',
    hint: 'Пустое место справа от последней свечи, в свечах',
  },
  {
    key: 'barSpacingPx',
    label: 'Ширина свечи (сжатие)',
    suffix: 'px',
    hint: 'Чем меньше значение, тем плотнее свечи и тем больше их влезает в окно',
  },
]

const onLayoutInput = (key: keyof ChartLayoutSettings, event: Event): void => {
  const target = event.target as HTMLInputElement
  const parsed = Number(target.value.replace(/[^0-9]/g, ''))
  layoutDraft[key] = clampChartLayoutValue(key, parsed)
  markDirty()
}

const onLayoutBlur = (key: keyof ChartLayoutSettings, event: Event): void => {
  const target = event.target as HTMLInputElement
  target.value = String(layoutDraft[key])
}

const weightsDraft = reactive<Partial<Record<WeightedColumnKey, number>>>({})
const colorsDraft = reactive<Partial<Record<WeightedColumnKey, string>>>({})

const syncWeightsDraft = (): void => {
  for (const key of SIDEBAR_WEIGHT_KEYS) {
    if (weights[key] !== undefined) weightsDraft[key] = weights[key]
    else delete weightsDraft[key]
    if (colors[key] !== undefined) colorsDraft[key] = colors[key]
    else delete colorsDraft[key]
  }
}

syncWeightsDraft()

watch(
  () => props.isOpen,
  (isOpen) => {
    if (isOpen) {
      draftSession = openDraftSession()
      syncWeightsDraft()
      syncAppearanceDraft()
      syncLayoutDraft()
    }
  },
)

const applyWeightsDraft = (): void => {
  for (const key of SIDEBAR_WEIGHT_KEYS) {
    setWeight(key, weightsDraft[key] ?? null)
    setColor(key, colorsDraft[key] ?? null)
  }
}

const onWeightSlide = (key: WeightedColumnKey, value: number): void => {
  weightsDraft[key] = value
  markDirty()
}

const onColorChange = (key: WeightedColumnKey, event: Event): void => {
  const target = event.target as HTMLInputElement
  if (!target.value) return
  colorsDraft[key] = target.value
  markDirty()
}

const onWeightToggle = (key: WeightedColumnKey, event: Event): void => {
  const target = event.target as HTMLInputElement
  if (target.checked) {
    if (weightsDraft[key] === undefined) {
      weightsDraft[key] = SIDEBAR_FILTER_RANGES[key].indexToValue(0)
    }
  } else {
    delete weightsDraft[key]
  }
  markDirty()
}

const levelTimeframeOptions: UiTermMultiSelectOption[] = LEVEL_TIMEFRAMES.map((timeframe) => ({ value: timeframe, label: timeframe }))

const toLevelTimeframes = (values: string[]): LevelTimeframe[] =>
  LEVEL_TIMEFRAMES.filter((timeframe) => values.includes(timeframe))

const METRIC_ROWS: Array<{ key: ChartMetricKey; label: string }> = [
  { key: 'change24h', label: 'Изменение 24ч' },
  { key: 'natr', label: 'NATR, 1м/15' },
  { key: 'natr1m30', label: 'NATR, 1м/30' },
  { key: 'natr5m14', label: 'NATR, 5м/14' },
  { key: 'range5m', label: 'Диапазон 5м' },
  { key: 'correlation', label: 'Корреляция' },
  { key: 'tradesCount', label: 'Кол-во сделок 24ч' },
  { key: 'volume24h', label: 'Объём 24ч ($)' },
]

const metricValues = computed<Record<ChartMetricKey, boolean>>(() => ({
  change24h: props.chartShowChange24h,
  natr: props.chartShowNatr,
  natr1m30: props.chartShowNatr1m30,
  natr5m14: props.chartShowNatr5m14,
  range5m: props.chartShowRange5m,
  correlation: props.chartShowCorrelation,
  tradesCount: props.chartShowTradesCount,
  volume24h: props.chartShowVolume24h,
}))

const isDirty = (): boolean => {
  if (densitySectionRef.value?.isDirty) return true
  if (legacyDensitySectionRef.value?.isDirty) return true
  return settingsChanged.value
}

const SECTIONS_WITHOUT_SAVE: AppSettingsSection[] = ['telegram', 'hotkeys', 'custom_alerts']

const showSaveButton = (): boolean => !SECTIONS_WITHOUT_SAVE.includes(props.activeSettingsSection)

const flashSaved = (): void => {
  if (savedMessageTimer) clearTimeout(savedMessageTimer)
  showSavedMessage.value = true
  savedMessageTimer = setTimeout(() => {
    showSavedMessage.value = false
  }, 1500)
}

const onSave = (): void => {
  commitDraftSession(draftSession, () => {
    if (props.activeSettingsSection === 'densities') {
      if (props.densityMode === 'legacy') legacyDensitySectionRef.value?.save()
      else densitySectionRef.value?.save()
    } else if (props.activeSettingsSection === 'notifications') {
      emit('saveNotificationSettings')
    } else {
      if (props.activeSettingsSection === 'symbol_list') applyWeightsDraft()
      if (props.activeSettingsSection === 'chart') {
        setAppearance({ ...appearanceDraft })
        setLayout({ ...layoutDraft })
      }
      emit('saveSettings')
    }
  })
  settingsChanged.value = false
  flashSaved()
}

const tryClose = (): void => {
  if (isDirty()) {
    confirmingClose.value = true
  } else {
    confirmingClose.value = false
    emit('close')
  }
}

const confirmClose = (): void => {
  confirmingClose.value = false
  settingsChanged.value = false
  emit('close')
}

const cancelClose = (): void => {
  confirmingClose.value = false
}
</script>

<template>
  <Transition name="modal">
    <div
      v-if="props.isOpen"
      class="app-page__settings-overlay"
      @click="tryClose"
    >
      <div
        class="app-page__settings-modal"
        @click.stop
      >
        <aside class="app-page__settings-nav custom-scrollbar">
          <UiTermIconButton
            v-if="isMobile"
            class="app-page__settings-close"
            label="Закрыть настройки"
            :size="40"
            :icon-size="20"
            @click="tryClose"
          >
            <XMarkIcon />
          </UiTermIconButton>
          <ul class="app-page__settings-nav-list">
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'chart' }"
              role="button"
              tabindex="0"
              @click="emit('setSection', 'chart')"
              @keydown.enter.prevent="emit('setSection', 'chart')"
              @keydown.space.prevent="emit('setSection', 'chart')"
            >
              График
            </li>
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'indicators' }"
              role="button"
              tabindex="0"
              @click="emit('setSection', 'indicators')"
              @keydown.enter.prevent="emit('setSection', 'indicators')"
              @keydown.space.prevent="emit('setSection', 'indicators')"
            >
              Индикаторы
            </li>
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'symbol_list' }"
              role="button"
              tabindex="0"
              @click="emit('setSection', 'symbol_list')"
              @keydown.enter.prevent="emit('setSection', 'symbol_list')"
              @keydown.space.prevent="emit('setSection', 'symbol_list')"
            >
              Список монет
            </li>
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'densities' }"
              role="button"
              tabindex="0"
              data-testid="settings-nav-densities"
              @click="emit('setSection', 'densities')"
              @keydown.enter.prevent="emit('setSection', 'densities')"
              @keydown.space.prevent="emit('setSection', 'densities')"
            >
              Плотности
            </li>
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'notifications' }"
              role="button"
              tabindex="0"
              @click="emit('setSection', 'notifications')"
              @keydown.enter.prevent="emit('setSection', 'notifications')"
              @keydown.space.prevent="emit('setSection', 'notifications')"
            >
              Уведомления
            </li>
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'custom_alerts' }"
              role="button"
              tabindex="0"
              data-testid="settings-nav-custom-alerts"
              @click="emit('setSection', 'custom_alerts')"
              @keydown.enter.prevent="emit('setSection', 'custom_alerts')"
              @keydown.space.prevent="emit('setSection', 'custom_alerts')"
            >
              Комбо-алерты
            </li>
            <li
              v-if="!isMobile"
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'hotkeys' }"
              role="button"
              tabindex="0"
              @click="emit('setSection', 'hotkeys')"
              @keydown.enter.prevent="emit('setSection', 'hotkeys')"
              @keydown.space.prevent="emit('setSection', 'hotkeys')"
            >
              Горячие клавиши
            </li>
            <li
              class="app-page__settings-nav-item"
              :class="{ 'app-page__settings-nav-item_active': props.activeSettingsSection === 'telegram' }"
              data-testid="settings-nav-telegram"
              role="button"
              tabindex="0"
              @click="emit('setSection', 'telegram')"
              @keydown.enter.prevent="emit('setSection', 'telegram')"
              @keydown.space.prevent="emit('setSection', 'telegram')"
            >
              Telegram
            </li>
          </ul>
          <a
            class="app-page__settings-attribution"
            href="https://www.tradingview.com/"
            target="_blank"
            rel="noopener noreferrer"
          >
            TradingView Lightweight Charts™
            <span>Copyright © 2025 TradingView, Inc.</span>
          </a>
        </aside>
        <div class="app-page__settings-panel">
        <div class="app-page__settings-content custom-scrollbar">
          <div
            v-if="props.activeSettingsSection === 'symbol_list'"
            class="app-page__settings-section"
          >
            <AppSettingsBlacklist
              :model-value="props.blacklistDraft"
              :search-index="props.searchIndex"
              @update:model-value="markDirty(); emit('update:blacklistDraft', $event)"
            />
            <div class="app-page__settings-weights-group">
              <div class="app-page__settings-weights-title">Выделяемые значения</div>
              <div
                v-for="key in SIDEBAR_WEIGHT_KEYS"
                :key="key"
                class="app-page__weight-row"
                :class="{ 'app-page__weight-row_disabled': weightsDraft[key] === undefined }"
              >
                <label class="app-page__weight-row-toggle">
                  <input
                    type="checkbox"
                    class="app-page__weight-row-checkbox"
                    :checked="weightsDraft[key] !== undefined"
                    :aria-label="`Включить ${SIDEBAR_WEIGHT_LABELS[key]}`"
                    @change="onWeightToggle(key, $event)"
                  >
                  <span class="app-page__weight-row-label">
                    {{ SIDEBAR_WEIGHT_LABELS[key] }}
                    <span class="app-page__weight-row-op">{{ SIDEBAR_WEIGHT_OP_SYMBOLS[SIDEBAR_WEIGHT_OPS[key]] }}</span>
                  </span>
                </label>
                <div class="app-page__weight-row-controls">
                  <SidebarRangeSlider
                    :value="weightsDraft[key] ?? null"
                    :range="SIDEBAR_FILTER_RANGES[key]"
                    :format-value="(v) => formatWeightValue(key, v)"
                    @update:value="onWeightSlide(key, $event)"
                  />
                  <label
                    class="app-page__weight-color-swatch"
                    :style="{ background: colorsDraft[key] ?? DEFAULT_SIDEBAR_WEIGHT_COLOR }"
                    :aria-label="`Цвет выделения для ${SIDEBAR_WEIGHT_LABELS[key]}`"
                  >
                    <input
                      type="color"
                      class="app-page__weight-color-input"
                      :value="colorsDraft[key] ?? DEFAULT_SIDEBAR_WEIGHT_COLOR"
                      @input="onColorChange(key, $event)"
                      @change="onColorChange(key, $event)"
                    >
                  </label>
                </div>
              </div>
            </div>
          </div>
          <div
            v-else-if="props.activeSettingsSection === 'chart'"
            class="app-page__settings-section"
          >
            <div
              v-if="!isMobile"
              class="app-page__settings-row app-page__settings-row_stack"
            >
              <span class="app-page__settings-label">Размер сетки</span>
              <AppSettingsGridPicker
                :model-value="props.gridSizeDraft"
                :max-dim="GRID_MAX_DIM"
                @update:model-value="markDirty(); emit('update:gridSizeDraft', $event)"
              />
            </div>
            <label
              v-for="row in LAYOUT_ROWS"
              :key="row.key"
              class="app-page__settings-row"
            >
              <span
                class="app-page__settings-label app-page__settings-label_tip"
                :data-tooltip="row.hint"
              >{{ row.label }}</span>
              <span class="app-page__settings-suffix-field">
                <input
                  class="app-page__settings-input app-page__settings-input_suffix"
                  type="text"
                  inputmode="numeric"
                  pattern="[0-9]*"
                  :value="layoutDraft[row.key]"
                  @input="onLayoutInput(row.key, $event)"
                  @blur="onLayoutBlur(row.key, $event)"
                >
                <span class="app-page__settings-suffix">{{ row.suffix }}</span>
              </span>
            </label>
            <div class="app-page__settings-row">
              <span class="app-page__settings-label">Разметки на графиках</span>
              <button
                type="button"
                class="app-page__settings-danger-btn"
                @click="emit('clearAllDrawings')"
              >
                Очистить
              </button>
            </div>
            <template v-if="!isMobile">
              <label class="app-page__settings-row">
                <span class="app-page__settings-label">Отображать кнопку «Открыть в Vataga»</span>
                <input
                  class="app-page__settings-checkbox"
                  type="checkbox"
                  :checked="props.showVatagaButton"
                  @change="markDirty(); emit('showVatagaButtonChange', $event)"
                >
              </label>
              <label class="app-page__settings-row">
                <span class="app-page__settings-label">Отображать кнопку «Открыть в TigerTrade»</span>
                <input
                  class="app-page__settings-checkbox"
                  type="checkbox"
                  :checked="props.showTigerTradeButton"
                  @change="markDirty(); emit('showTigerTradeButtonChange', $event)"
                >
              </label>
              <div class="app-page__settings-row">
                <span class="app-page__settings-label">TigerTrade группа линковки</span>
                <LinkGroupPicker
                  :model-value="props.tigerTradeLinkGroup"
                  @update:model-value="selectLinkGroup"
                />
              </div>
            </template>
            <div class="app-page__settings-colors-group">
              <div class="app-page__settings-colors-head">
                <div class="app-page__settings-colors-title">Оформление</div>
                <button
                  type="button"
                  class="app-page__settings-colors-reset"
                  @click="resetAppearanceDraft"
                >
                  Сбросить
                </button>
              </div>
              <div
                class="app-page__settings-colors-preview"
                :style="{ background: appearanceDraft.backgroundColor }"
              >
                <div class="app-page__settings-colors-preview-pane">
                  <svg
                    width="120"
                    height="96"
                    viewBox="0 0 120 96"
                    aria-hidden="true"
                  >
                    <rect
                      x="45"
                      y="10"
                      width="2"
                      height="76"
                      :fill="appearanceDraft.wickUpColor"
                    />
                    <rect
                      x="36"
                      y="28"
                      width="20"
                      height="38"
                      rx="2"
                      :fill="appearanceDraft.upColor"
                      :stroke="appearanceDraft.borderUpColor"
                      stroke-width="2"
                    />
                    <rect
                      x="85"
                      y="6"
                      width="2"
                      height="72"
                      :fill="appearanceDraft.wickDownColor"
                    />
                    <rect
                      x="76"
                      y="18"
                      width="20"
                      height="30"
                      rx="2"
                      :fill="appearanceDraft.downColor"
                      :stroke="appearanceDraft.borderDownColor"
                      stroke-width="2"
                    />
                  </svg>
                  <div
                    class="app-page__settings-colors-preview-line"
                    :style="{ borderColor: appearanceDraft.priceLineDownColor }"
                  ></div>
                </div>
                <div class="app-page__settings-colors-preview-scale">
                  <span class="app-page__settings-colors-preview-tick app-page__settings-colors-preview-tick_top">64 500</span>
                  <span class="app-page__settings-colors-preview-tick app-page__settings-colors-preview-tick_bottom">63 500</span>
                  <div
                    class="app-page__settings-colors-preview-plaque"
                    :style="{ background: appearanceDraft.priceLineDownColor }"
                  >
                    <span>63 918</span>
                    <span>00:07</span>
                  </div>
                </div>
              </div>
              <div
                v-for="row in CANDLE_COLOR_ROWS"
                :key="row.label"
                class="app-page__settings-colors-row"
              >
                <span class="app-page__settings-label">{{ row.label }}</span>
                <div class="app-page__settings-color-cell">
                  <input
                    type="text"
                    class="app-page__settings-input app-page__settings-color-hex"
                    :value="appearanceDraft[row.up]"
                    spellcheck="false"
                    :aria-label="`${row.label} — лонг, HEX`"
                    @input="onAppearanceHexInput(row.up, $event)"
                    @blur="onAppearanceHexBlur(row.up, $event)"
                  >
                  <label
                    class="app-page__settings-color-swatch"
                    :style="{ background: appearanceDraft[row.up] }"
                    :aria-label="`${row.label} — лонг`"
                  >
                    <input
                      type="color"
                      class="app-page__weight-color-input"
                      :value="appearanceDraft[row.up]"
                      @input="onAppearanceColorChange(row.up, $event)"
                      @change="onAppearanceColorChange(row.up, $event)"
                    >
                  </label>
                </div>
                <div class="app-page__settings-color-cell">
                  <input
                    type="text"
                    class="app-page__settings-input app-page__settings-color-hex"
                    :value="appearanceDraft[row.down]"
                    spellcheck="false"
                    :aria-label="`${row.label} — шорт, HEX`"
                    @input="onAppearanceHexInput(row.down, $event)"
                    @blur="onAppearanceHexBlur(row.down, $event)"
                  >
                  <label
                    class="app-page__settings-color-swatch"
                    :style="{ background: appearanceDraft[row.down] }"
                    :aria-label="`${row.label} — шорт`"
                  >
                    <input
                      type="color"
                      class="app-page__weight-color-input"
                      :value="appearanceDraft[row.down]"
                      @input="onAppearanceColorChange(row.down, $event)"
                      @change="onAppearanceColorChange(row.down, $event)"
                    >
                  </label>
                </div>
              </div>
              <div class="app-page__settings-colors-row">
                <span class="app-page__settings-label">Цвет уровней</span>
                <div class="app-page__settings-color-cell app-page__settings-color-cell_bg">
                  <input
                    type="text"
                    class="app-page__settings-input app-page__settings-color-hex"
                    :value="appearanceDraft.levelColor"
                    spellcheck="false"
                    aria-label="Цвет уровней, HEX"
                    @input="onAppearanceHexInput('levelColor', $event)"
                    @blur="onAppearanceHexBlur('levelColor', $event)"
                  >
                  <label
                    class="app-page__settings-color-swatch"
                    :style="{ background: appearanceDraft.levelColor }"
                    aria-label="Цвет уровней"
                  >
                    <input
                      type="color"
                      class="app-page__weight-color-input"
                      :value="appearanceDraft.levelColor"
                      @input="onAppearanceColorChange('levelColor', $event)"
                      @change="onAppearanceColorChange('levelColor', $event)"
                    >
                  </label>
                </div>
              </div>
              <div class="app-page__settings-colors-row">
                <span class="app-page__settings-label">Фон графика</span>
                <div class="app-page__settings-color-cell app-page__settings-color-cell_bg">
                  <input
                    type="text"
                    class="app-page__settings-input app-page__settings-color-hex"
                    :value="appearanceDraft.backgroundColor"
                    spellcheck="false"
                    aria-label="Фон графика, HEX"
                    @input="onAppearanceHexInput('backgroundColor', $event)"
                    @blur="onAppearanceHexBlur('backgroundColor', $event)"
                  >
                  <label
                    class="app-page__settings-color-swatch"
                    :style="{ background: appearanceDraft.backgroundColor }"
                    aria-label="Фон графика"
                  >
                    <input
                      type="color"
                      class="app-page__weight-color-input"
                      :value="appearanceDraft.backgroundColor"
                      @input="onAppearanceColorChange('backgroundColor', $event)"
                      @change="onAppearanceColorChange('backgroundColor', $event)"
                    >
                  </label>
                </div>
              </div>
            </div>
          </div>
          <div
            v-else-if="props.activeSettingsSection === 'indicators'"
            class="app-page__settings-section"
          >
            <div class="app-page__settings-group-title app-page__settings-group-title_first">Область графика</div>
            <label
              v-for="row in METRIC_ROWS"
              :key="row.key"
              class="app-page__settings-row"
            >
              <span class="app-page__settings-label">{{ row.label }}</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="metricValues[row.key]"
                @change="markDirty(); emit('chartMetricChange', row.key, $event)"
              >
            </label>
            <div class="app-page__settings-row app-page__settings-row_with-control">
              <label
                class="app-page__settings-label"
                for="settings-chart-bigtrade"
              >Участники</label>
              <div
                class="app-page__settings-inline-control"
              >
                <span class="app-page__settings-sublabel">Мин. объём сделки, $</span>
                <input
                  class="app-page__settings-input app-page__settings-input_inline"
                  type="text"
                  inputmode="numeric"
                  pattern="[0-9]*"
                  :value="props.bigTradeNotificationSettings.chart_min_notional_usd"
                  @change="markDirty(); emit('bigTradeChange', { chart_min_notional_usd: Math.max(BIG_TRADE_MIN_NOTIONAL_USD, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)) })"
                >
                <span class="app-page__settings-sublabel">Мин. движение, %</span>
                <input
                  class="app-page__settings-input app-page__settings-input_inline"
                  type="text"
                  inputmode="decimal"
                  :value="props.bigTradeNotificationSettings.chart_min_move_percent"
                  @change="markDirty(); emit('bigTradeChange', { chart_min_move_percent: Math.max(0, Number(($event.target as HTMLInputElement).value) || 0) })"
                >
              </div>
              <input
                id="settings-chart-bigtrade"
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="props.showImpulses"
                @change="markDirty(), emit('showImpulsesChange', $event)"
              >
            </div>
            <label class="app-page__settings-row">
              <span class="app-page__settings-label">Плотности</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="props.showDensities"
                @change="markDirty(), emit('showDensitiesChange', $event)"
              >
            </label>
            <label class="app-page__settings-row">
              <span class="app-page__settings-label">Торговые сессии</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                data-testid="chart-show-trading-sessions"
                :checked="props.chartShowTradingSessions"
                @change="markDirty(); emit('chartShowTradingSessionsChange', $event)"
              >
            </label>
            <label class="app-page__settings-row">
              <span class="app-page__settings-label">TWAP</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="props.showTwaps"
                @change="markDirty(), emit('showTwapsChange', $event)"
              >
            </label>
            <div
              class="app-page__settings-row app-page__settings-row_timeframes"
            >
              <span class="app-page__settings-label">Уровни</span>
              <UiTermMultiSelect
                class="app-page__settings-level-timeframes"
                :model-value="props.chartMarketLevelTimeframes"
                :options="levelTimeframeOptions"
                placeholder="Выкл"
                @update:model-value="markDirty(); emit('chartMarketLevelTimeframesChange', toLevelTimeframes($event))"
              />
            </div>
            <label class="app-page__settings-row">
              <span class="app-page__settings-label">Трендовые уровни</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="props.chartShowTrendLines"
                @change="markDirty(), emit('chartShowTrendLinesChange', $event)"
              >
            </label>
            <div
              class="app-page__settings-row app-page__settings-row_timeframes"
            >
              <span class="app-page__settings-label">Пробитые уровни</span>
              <UiTermMultiSelect
                class="app-page__settings-level-timeframes"
                :model-value="props.chartBreakoutLevelTimeframes"
                :options="levelTimeframeOptions"
                placeholder="Выкл"
                @update:model-value="markDirty(); emit('chartBreakoutLevelTimeframesChange', toLevelTimeframes($event))"
              />
            </div>
            <label class="app-page__settings-row">
              <span class="app-page__settings-label">Фандинг</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="props.chartShowFunding"
                @change="markDirty(); emit('chartShowFundingChange', $event)"
              >
            </label>
            <div class="app-page__settings-group-title">Нижняя часть графика</div>
            <label class="app-page__settings-row">
              <span class="app-page__settings-label">Объём свечей</span>
              <input
                class="app-page__settings-checkbox"
                type="checkbox"
                :checked="props.chartShowVolume"
                @change="markDirty(); emit('chartShowVolumeChange', $event)"
              >
            </label>
          </div>
          <div
            v-else-if="props.activeSettingsSection === 'densities'"
          >
            <AppSettingsDensityModeSwitch
              :mode="props.densityMode"
              @update:mode="emit('update:densityMode', $event)"
            />
            <AppSettingsDensitiesLegacySection
              v-if="props.densityMode === 'legacy'"
              ref="legacyDensitySectionRef"
              :settings="props.legacyDensitySettings"
              :base-assets="props.densityBaseAssets"
              :server-base-sizes="props.densityServerBaseSizes"
              :server-default-base-size="props.densityServerDefaultBaseSize"
              :notification-settings="props.densityNotificationSettings"
              :tg-enabled="props.densityTgEnabled"
              :tg-chart="props.alertPreferences.tg_charts.density"
              :sound-settings="props.soundNotificationSettings"
              @update:settings="emit('update:legacyDensitySettings', $event)"
              @notification-toggle="(t, v) => { markDirty(); emit('densityNotificationToggle', t, v) }"
              @tg-enabled-change="(v) => { markDirty(); emit('densityTgEnabledChange', v) }"
              @tg-chart-change="(v) => { markDirty(); emit('alertTgChartChange', 'density', v) }"
              @sound-select="(t, id) => { markDirty(); emit('soundSelect', t, id) }"
            />
            <AppSettingsDensitiesSection
              v-else
              ref="densitySectionRef"
              :settings="props.densitySettings"
              :notification-settings="props.densityNotificationSettings"
              :tg-enabled="props.densityTgEnabled"
              :tg-chart="props.alertPreferences.tg_charts.density"
              :sound-settings="props.soundNotificationSettings"
              @update:settings="emit('update:densitySettings', $event)"
              @notification-toggle="(t, v) => { markDirty(); emit('densityNotificationToggle', t, v) }"
              @tg-enabled-change="(v) => { markDirty(); emit('densityTgEnabledChange', v) }"
              @tg-chart-change="(v) => { markDirty(); emit('alertTgChartChange', 'density', v) }"
              @sound-select="(t, id) => { markDirty(); emit('soundSelect', t, id) }"
            />
          </div>
          <div v-else-if="props.activeSettingsSection === 'custom_alerts'">
            <AppSettingsCustomAlertsSection
              :search-index="props.searchIndex"
              :telegram-linked="props.isTelegramConfigured === true"
            />
          </div>
          <div
            v-else-if="props.activeSettingsSection === 'notifications'"
          >
            <AppSettingsNotificationsSection
              :settings="props.impulseNotificationSettings"
              :big-trade-settings="props.bigTradeNotificationSettings"
              :twap-settings="props.twapNotificationSettings"
              :uptick-settings="props.uptickNotificationSettings"
              :alert-preferences="props.alertPreferences"
              :sound-settings="props.soundNotificationSettings"
              :search-index="props.searchIndex"
              @toggle="(g, e, v) => { markDirty(); emit('impulseNotificationToggle', g, e, v) }"
              @big-trade-change="(patch) => { markDirty(); emit('bigTradeChange', patch) }"
              @big-trade-exchange-toggle="(e, v) => { markDirty(); emit('bigTradeExchangeToggle', e, v) }"
              @aggtade-min-volume-input="(v) => { markDirty(); emit('aggtadeMinVolumeInput', v) }"
              @aggtrade-threshold-input="(field, v) => { markDirty(); emit('aggtradeThresholdInput', field, v) }"
              @aggtade-min-percent-input="(v) => { markDirty(); emit('aggtadeMinPercentInput', v) }"
              @aggtade-subscribed-assets-change="(v) => { markDirty(); emit('aggtadeSubscribedAssetsChange', v) }"
              @aggtade-ignored-assets-change="(v) => { markDirty(); emit('aggtadeIgnoredAssetsChange', v) }"
              @kline-ignored-assets-change="(v) => { markDirty(); emit('klineIgnoredAssetsChange', v) }"
              @impulse-open-tiger-trade-change="(v) => { markDirty(); emit('impulseNotificationOpenTigerTradeChange', v) }"
              @impulse-open-vataga-change="(v) => { markDirty(); emit('impulseNotificationOpenVatagaChange', v) }"
              @impulse-link-group-change="(v) => { markDirty(); emit('impulseNotificationLinkGroupChange', v) }"
              @impulse-open-cooldown-input="(v) => { markDirty(); emit('impulseNotificationOpenCooldownInput', v) }"
              @twap-enabled-change="(v) => { markDirty(); emit('twapNotificationEnabledChange', v) }"
              @twap-min-notional-input="(v) => { markDirty(); emit('twapNotificationMinNotionalInput', v) }"
              @uptick-enabled-change="(venue, v) => { markDirty(); emit('uptickNotificationEnabledChange', venue, v) }"
              @uptick-ignored-assets-change="(v) => { markDirty(); emit('uptickNotificationIgnoredAssetsChange', v) }"
              @uptick-open-tiger-trade-change="(v) => { markDirty(); emit('uptickNotificationOpenTigerTradeChange', v) }"
              @uptick-open-vataga-change="(v) => { markDirty(); emit('uptickNotificationOpenVatagaChange', v) }"
              @uptick-link-group-change="(v) => { markDirty(); emit('uptickNotificationLinkGroupChange', v) }"
              @uptick-open-cooldown-input="(v) => { markDirty(); emit('uptickNotificationOpenCooldownInput', v) }"
              @alert-tg-enabled-change="(v) => { markDirty(); emit('alertTgEnabledChange', v) }"
              @alert-tg-chart-change="(s, v) => { markDirty(); emit('alertTgChartChange', s, v) }"
              @alert-trend-tg-enabled-change="(v) => { markDirty(); emit('alertTrendTgEnabledChange', v) }"
              @alert-twap-tg-enabled-change="(v) => { markDirty(); emit('alertTwapTgEnabledChange', v) }"
              @alert-uptick-tg-enabled-change="(v) => { markDirty(); emit('alertUptickTgEnabledChange', v) }"
              @alert-impulse-tg-enabled-change="(g, v) => { markDirty(); emit('alertImpulseTgEnabledChange', g, v) }"
              @sound-enabled-change="(v) => { markDirty(); emit('soundEnabledChange', v) }"
              @sound-volume-change="(v) => { markDirty(); emit('soundVolumeChange', v) }"
              @sound-select="(t, id) => { markDirty(); emit('soundSelect', t, id) }"
            />
          </div>
          <AppSettingsHotkeysSection
            v-else-if="props.activeSettingsSection === 'hotkeys'"
          />
          <AppSettingsTelegramSection
            v-else-if="props.activeSettingsSection === 'telegram'"
            :is-configured="props.isTelegramConfigured"
          />
        </div>
        <div
          v-if="showSaveButton()"
          class="app-page__settings-footer"
        >
          <Transition name="fade-quick">
            <span
              v-if="showSavedMessage"
              class="app-page__settings-saved"
            >
              Сохранено
            </span>
          </Transition>
          <button
            type="button"
            class="app-page__settings-save-btn"
            :disabled="props.isSettingsSaving && props.activeSettingsSection !== 'densities' && props.activeSettingsSection !== 'notifications'"
            @click="onSave"
          >
            {{ props.isSettingsSaving && props.activeSettingsSection !== 'densities' && props.activeSettingsSection !== 'notifications' ? 'Сохранение…' : 'Сохранить' }}
          </button>
        </div>
        </div>

        <Transition name="modal">
          <div
            v-if="confirmingClose"
            class="app-page__settings-confirm"
            @click.stop
          >
            <div class="app-page__settings-confirm-box">
              <p class="app-page__settings-confirm-text">
                У вас есть несохранённые изменения. Вы уверены что хотите закрыть окно?
              </p>
              <div class="app-page__settings-confirm-actions">
                <button
                  type="button"
                  class="app-page__settings-confirm-btn app-page__settings-confirm-btn_cancel"
                  @click="cancelClose"
                >
                  Отмена
                </button>
                <button
                  type="button"
                  class="app-page__settings-confirm-btn app-page__settings-confirm-btn_confirm"
                  @click="confirmClose"
                >
                  Закрыть
                </button>
              </div>
            </div>
          </div>
        </Transition>
      </div>
    </div>
  </Transition>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__settings-weights-group {
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--app-border, #333);
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  & .app-page__settings-group-title {
    margin-top: 10px;
    padding-bottom: 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    color: var(--app-text);
    font-size: 13px;
    font-weight: 600;
  }

  & .app-page__settings-group-title_first {
    margin-top: 0;
  }

  & .app-page__settings-weights-title {
    color: var(--app-muted);
    font-size: 13px;
    margin-bottom: 4px;
  }

  & .app-page__weight-row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 5px 8px;
    margin: 0 -8px;
    border-radius: var(--app-radius-sm);
    transition: background 0.1s ease;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__weight-row_disabled .app-page__weight-row-label,
  & .app-page__weight-row_disabled .app-page__weight-row-controls {
    opacity: 0.45;
    pointer-events: none;
  }

  & .app-page__weight-row-checkbox {
    flex: 0 0 auto;
    margin: 0;
    width: 14px;
    height: 14px;
    cursor: pointer;
  }

  & .app-page__weight-row-toggle {
    display: inline-flex;
    align-items: center;
    align-self: stretch;
    gap: 12px;
    flex: 0 0 auto;
    margin: -5px 0 -5px -8px;
    padding: 5px 0 5px 8px;
    cursor: pointer;
  }

  & .app-page__weight-row-label {
    flex: 0 0 220px;
    color: var(--app-muted);
    font-size: 13px;
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
  }

  & .app-page__weight-row-op {
    color: var(--app-muted);
    font-size: 13px;
  }

  & .app-page__weight-row-controls {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
  }

  & .app-page__weight-row-controls .range-slider {
    flex: 1;
    min-width: 0;
  }

  & .app-page__weight-color-swatch {
    position: relative;
    display: inline-block;
    width: 22px;
    height: 22px;
    border: 1px solid var(--app-border, #333);
    border-radius: 4px;
    cursor: pointer;
    flex-shrink: 0;

    &:hover {
      border-color: color-mix(in srgb, var(--app-accent), white 22%);
    }
  }

  & .app-page__weight-color-input {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    opacity: 0;
    border: 0;
    padding: 0;
    cursor: pointer;
  }

  & .app-page__settings-colors-group {
    margin-top: 10px;
    padding-top: 12px;
    border-top: 1px solid var(--app-border, #333);
    display: grid;
    gap: 10px;
  }

  & .app-page__settings-colors-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  & .app-page__settings-colors-title {
    color: var(--app-text);
    font-size: 14px;
  }

  & .app-page__settings-colors-preview {
    display: flex;
    align-items: stretch;
    width: min(100%, 240px);
    aspect-ratio: 4 / 2;
    margin: 0 auto;
    border: 1px solid var(--app-border, #333);
    border-radius: var(--app-radius-sm);
    overflow: hidden;
  }

  & .app-page__settings-colors-preview-pane {
    flex: 1;
    min-width: 0;
    position: relative;
    display: flex;
    justify-content: flex-end;
  }

  & .app-page__settings-colors-preview-pane svg {
    margin-right: 16px;
    height: 100%;
  }

  & .app-page__settings-colors-preview-line {
    position: absolute;
    left: 0;
    right: 0;
    top: 50%;
    border-top: 1px dashed;
  }

  & .app-page__settings-colors-preview-scale {
    position: relative;
    width: 64px;
    flex-shrink: 0;
    font-size: 11px;
    color: #d6d9e5;
  }

  & .app-page__settings-colors-preview-tick {
    position: absolute;
    left: 6px;
    opacity: 0.7;
  }

  & .app-page__settings-colors-preview-tick_top {
    top: 8px;
  }

  & .app-page__settings-colors-preview-tick_bottom {
    bottom: 8px;
  }

  & .app-page__settings-colors-preview-plaque {
    position: absolute;
    left: 0;
    right: 0;
    top: calc(50% - 13px);
    height: 26px;
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    justify-content: center;
    padding-left: 6px;
    color: #ffffff;
    font-size: 10px;
    line-height: 1.15;
  }

  & .app-page__settings-colors-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 12px;
  }

  & .app-page__settings-color-cell {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  & .app-page__settings-color-cell_bg {
    grid-column: 3;
  }

  & .app-page__settings-color-hex {
    width: 76px;
    font-size: 12px;
  }

  & .app-page__settings-colors-reset {
    height: 24px;
    padding: 0 10px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    cursor: pointer;
    font-size: 12px;
    line-height: 1;

    &:hover {
      background: var(--app-surface);
    }
  }

  & .app-page__settings-color-swatch {
    position: relative;
    display: inline-block;
    width: 28px;
    height: 28px;
    border: 1px solid var(--app-border, #333);
    border-radius: 8px;
    cursor: pointer;
    flex-shrink: 0;

    &:hover {
      border-color: color-mix(in srgb, var(--app-accent), white 22%);
    }
  }

  & .app-page__settings-overlay {
    position: fixed;
    inset: 0;
    z-index: 120;
    display: flex;
    align-items: flex-start;
    justify-content: center;
    padding-top: 80px;
    background: rgba(0, 0, 0, 0.6);
    backdrop-filter: blur(2px);
  }

  & .app-page__settings-modal {
    width: min(1060px, calc(100vw - 48px));
    height: min(800px, calc(100vh - 64px));
    margin: 0 16px;
    background: var(--app-surface);
    border: 1px solid var(--app-border, #333);
    border-radius: var(--app-radius-lg);
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.4);
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr);
    align-items: stretch;
    box-sizing: border-box;
    overflow: hidden;
  }

  & .app-page__settings-nav {
    border-right: 1px solid var(--grid-separator-color);
    padding: 0;
    display: flex;
    flex-direction: column;
  }

  & .app-page__settings-nav-list {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  & .app-page__settings-nav-item {
    height: 32px;
    background: transparent;
    color: var(--app-text);
    display: flex;
    align-items: center;
    padding: 0 12px;
    border-radius: 0;
    cursor: pointer;
    user-select: none;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__settings-nav-item_active {
    background: color-mix(in srgb, var(--app-accent), transparent 55%);
    color: var(--app-text-strong);
  }

  & .app-page__settings-attribution {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-top: auto;
    padding: 12px;
    color: var(--app-text);
    font-size: 11px;
    line-height: 1.3;
    text-decoration: none;

    &:hover {
      color: var(--app-text-strong);
    }
  }

  & .app-page__settings-panel {
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  & .app-page__settings-content {
    padding: 12px;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
    overflow-y: auto;
    overflow-x: hidden;
    flex: 1;
    min-height: 0;
  }

  & .app-page__settings-footer {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 10px;
    height: 32px;
    padding: 0 12px;
    border-top: 1px solid var(--grid-separator-color);
  }

  & .app-page__settings-saved {
    font-size: 0.78rem;
    color: #2ea043;
  }

  .fade-quick-enter-active {
    transition: opacity 0.15s ease;
  }

  .fade-quick-leave-active {
    transition: opacity 0.4s ease;
  }

  .fade-quick-enter-from,
  .fade-quick-leave-to {
    opacity: 0;
  }

  & .app-page__settings-section {
    display: grid;
    gap: 10px;
  }

  & .app-page__settings-section_telegram {
    align-content: start;
    max-width: 560px;
  }

  & .app-page__settings-telegram-meta {
    display: grid;
    gap: 4px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    padding: 8px;
  }

  & .app-page__settings-telegram-value {
    font-size: 12px;
    color: var(--app-text);
    word-break: break-all;
  }

  & .app-page__settings-save-btn {
    height: 28px;
    padding: 0 12px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    cursor: pointer;
    line-height: 1;

    &:hover:not(:disabled) {
      background: var(--app-surface);
    }

    &:disabled {
      opacity: 0.6;
      cursor: default;
    }
  }

  & .app-page__settings-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 92px;
    align-items: center;
    gap: 12px;
    padding: 5px 8px;
    margin: 0 -8px;
    border-radius: var(--app-radius-sm);
    transition: background 0.1s ease;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & label.app-page__settings-row {
    cursor: pointer;
  }

  & .app-page__settings-row_disabled {
    opacity: 0.5;
  }

  & .app-page__settings-row_stack {
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
    align-items: start;
  }

  & .app-page__settings-row_sound {
    grid-template-columns: minmax(0, 1fr) minmax(120px, 180px);
  }

  & .app-page__settings-row_timeframes {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  & .app-page__settings-row_with-control {
    grid-template-columns: minmax(0, 1fr) auto 92px;
  }

  & .app-page__settings-inline-control {
    display: inline-flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
  }

  & .app-page__settings-slider {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 132px;
    height: 24px;
    padding: 0 8px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--app-surface), black 8%);
    overflow: hidden;
    user-select: none;
    -webkit-user-select: none;

    &:focus-within {
      border-color: color-mix(in srgb, var(--app-accent), white 22%);
    }
  }

  & .app-page__settings-slider-bar {
    position: absolute;
    inset: 0 auto 0 0;
    background: color-mix(in srgb, var(--app-accent), transparent 45%);
    pointer-events: none;
  }

  & .app-page__settings-slider-label,
  & .app-page__settings-slider-value {
    position: relative;
    z-index: 1;
    color: var(--app-text);
    font-size: 11px;
    white-space: nowrap;
    pointer-events: none;
  }

  & .app-page__settings-slider-range {
    position: absolute;
    inset: 0;
    z-index: 2;
    width: 100%;
    height: 100%;
    margin: 0;
    border: 0;
    background: transparent;
    opacity: 0;
    cursor: ew-resize;
    appearance: none;
    -webkit-appearance: none;

    &:focus {
      outline: none;
    }
  }

  & .app-page__settings-sublabel {
    font-size: 12px;
    color: var(--app-muted);
    white-space: nowrap;
  }

  & .app-page__settings-input_inline {
    width: 92px;
  }

  & .app-page__settings-suffix-field {
    position: relative;
    display: inline-flex;
    align-items: center;
  }

  & .app-page__settings-input_suffix {
    width: 92px;
    padding-right: 30px;
  }

  & .app-page__settings-suffix {
    position: absolute;
    right: 8px;
    font-size: 11px;
    color: var(--app-muted);
    pointer-events: none;
  }

  & .app-page__settings-label_tip {
    position: relative;
    cursor: default;
    justify-self: start;

    &::after {
      content: attr(data-tooltip);
      position: absolute;
      left: 0;
      top: calc(100% + 6px);
      padding: 4px 8px;
      border-radius: var(--app-radius-sm);
      background: var(--app-surface-strong);
      border: 1px solid var(--app-border);
      color: var(--app-text);
      font-size: 11px;
      white-space: normal;
      max-width: 240px;
      width: max-content;
      pointer-events: none;
      opacity: 0;
      z-index: 100;
      transition: opacity 0.1s ease;
    }

    &:hover::after {
      opacity: 1;
    }
  }

  & .app-page__settings-level-timeframes {
    min-width: 140px;
  }

  & .app-page__settings-label {
    font-size: 12px;
    color: var(--app-muted);
    white-space: nowrap;
  }

  & label.app-page__settings-label {
    cursor: pointer;
  }

  & .app-page__settings-input {
    height: 28px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    padding: 0 8px;
    box-sizing: border-box;
    outline: none;

    &:focus {
      border-color: var(--app-accent);
    }

    &::-webkit-outer-spin-button,
    &::-webkit-inner-spin-button {
      -webkit-appearance: none;
      margin: 0;
    }

    -moz-appearance: textfield;

    &:disabled {
      cursor: not-allowed;
      opacity: 0.7;
    }
  }


  & .app-page__settings-checkbox {
    width: 16px;
    height: 16px;
    margin: 0 0 0 auto;
    accent-color: var(--app-accent);
    cursor: pointer;

    &:disabled {
      cursor: not-allowed;
      opacity: 0.7;
    }
  }

  & .app-page__settings-danger-btn {
    height: 28px;
    padding: 0 12px;
    border: 1px solid color-mix(in srgb, var(--app-danger, #e53e3e), transparent 50%);
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-danger, #e53e3e);
    cursor: pointer;
    font-size: 12px;
    line-height: 1;

    &:hover {
      background: color-mix(in srgb, var(--app-danger, #e53e3e), transparent 90%);
    }
  }

  & .app-page__settings-confirm {
    position: absolute;
    inset: 0;
    z-index: 10;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.5);
    backdrop-filter: blur(2px);
  }

  & .app-page__settings-confirm-box {
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-md);
    padding: 20px 24px;
    max-width: 340px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  & .app-page__settings-confirm-text {
    margin: 0;
    font-size: 0.86rem;
    color: var(--app-text);
    line-height: 1.4;
  }

  & .app-page__settings-confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  & .app-page__settings-confirm-btn {
    height: 28px;
    padding: 0 12px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    cursor: pointer;
    font-size: 0.82rem;

    &:hover {
      background: var(--app-surface);
    }
  }

  & .app-page__settings-confirm-btn_confirm {
    border-color: var(--app-danger, #e53e3e);
    color: var(--app-danger, #e53e3e);

    &:hover {
      background: color-mix(in srgb, var(--app-danger, #e53e3e), transparent 90%);
    }
  }
}

.app-page.app-page_mobile {
  & .app-page__settings-overlay {
    align-items: stretch;
    padding: 0;
  }

  & .app-page__settings-modal {
    width: 100%;
    height: 100dvh;
    margin: 0;
    border: 0;
    border-radius: 0;
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: auto minmax(0, 1fr);
  }

  & .app-page__settings-nav {
    flex-direction: row;
    align-items: stretch;
    border-right: 0;
    border-bottom: 1px solid var(--grid-separator-color);
    overflow-x: auto;
    overflow-y: hidden;
  }

  & .app-page__settings-close {
    flex-shrink: 0;
    border-radius: 0;
  }

  & .app-page__settings-nav-list {
    display: flex;
  }

  & .app-page__settings-nav-item {
    height: 40px;
    white-space: nowrap;
  }

  & .app-page__settings-attribution {
    flex-shrink: 0;
    justify-content: center;
    margin: 0;
    padding: 0 12px;
    white-space: nowrap;
  }

  & .app-page__settings-footer {
    height: 48px;
  }

  & .app-page__settings-save-btn {
    height: 36px;
    padding: 0 20px;
  }

  & .app-page__settings-section {
    grid-template-columns: minmax(0, 1fr);
  }

  & .app-page__settings-label {
    white-space: normal;
  }

  & .app-page__settings-row_with-control {
    grid-template-columns: minmax(0, 1fr) 92px;
    grid-template-areas:
      'label check'
      'control control';
    row-gap: 8px;

    & > .app-page__settings-label {
      grid-area: label;
    }

    & > .app-page__settings-checkbox {
      grid-area: check;
    }

    & > .app-page__settings-inline-control {
      grid-area: control;
      display: grid;
      grid-template-columns: minmax(0, 1fr) 92px;
      row-gap: 6px;
    }
  }
}
</style>
