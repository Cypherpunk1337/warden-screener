<script setup lang="ts">
import gateIcon from '@/shared/assets/exchanges/gate-icon.svg'
import asterIcon from '@/shared/assets/exchanges/aster-icon.svg'
import bitgetIcon from '@/shared/assets/exchanges/bitget-icon.svg'
import kucoinIcon from '@/shared/assets/exchanges/kucoin-icon.svg'
import hyperliquidIcon from '@/shared/assets/exchanges/hyperliquid-icon.svg'
import { computed, inject, onMounted, ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { Alert, TrendAlert } from '@/shared/api/types'
import {
  ACTIVE_ALERTS_KEY,
  ACTIVE_TREND_ALERTS_KEY,
  type ActiveAlertsAPI,
  type ActiveTrendAlertsAPI,
} from '@/shared/composables'
import type { ImpulseNotificationSettings } from '@/shared/composables/useImpulseNotificationSettings'
import { BIG_TRADE_MIN_NOTIONAL_USD, type BigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import type { TwapNotificationSettings } from '@/shared/composables/useTwapNotificationSettings'
import type { UptickNotificationSettings } from '@/shared/composables/useUptickNotificationSettings'
import type { AlertPreferences, TgChartPreference, TgChartSection } from '@/shared/api/types'
import type { NotificationSoundSettings, NotificationSoundType } from '@/shared/composables'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import SymbolListPicker from '@/shared/ui/symbol-list-picker/ui/SymbolListPicker.vue'
import binanceIcon from '@/shared/assets/exchanges/binance-icon.svg'
import bybitIcon from '@/shared/assets/exchanges/bybit-icon.svg'
import okxIcon from '@/shared/assets/exchanges/okx-icon.svg'
import { UPTICK_VENUES } from '@/shared/ws'
import SoundPicker from './SoundPicker.vue'
import LinkGroupPicker from './LinkGroupPicker.vue'
import { UiTermHint, UiTermMultiSelect, UiTermSlider, type UiTermMultiSelectOption } from '@/shared/ui/terminal'
import AppSettingsTgChartRow from './AppSettingsTgChartRow.vue'

const bigTradeIgnoredAssets = ref<string[]>([])

const bigTradeSearchIndex = computed(() => {
  if (bigTradeIgnoredAssets.value.length === 0) return props.searchIndex
  const ignored = new Set(bigTradeIgnoredAssets.value)
  return props.searchIndex.filter((group) => !ignored.has(group.baseAsset.toUpperCase()))
})

const subscribeTooltip = computed(() => {
  const base = 'Если список пуст — уведомления приходят по всем монетам. Если в списке есть монеты — только по ним.'
  if (bigTradeIgnoredAssets.value.length === 0) return base
  return `${base} Не отслеживаются: ${bigTradeIgnoredAssets.value.join(', ')} — там почти каждая сделка крупная, и сигнал теряет смысл.`
})

onMounted(() => {
  apiClient.getBigTradeIgnoredAssets()
    .then((items) => { bigTradeIgnoredAssets.value = items })
    .catch(() => { bigTradeIgnoredAssets.value = [] })
})

const props = defineProps<{
  settings: ImpulseNotificationSettings
  bigTradeSettings: BigTradeNotificationSettings
  twapSettings: TwapNotificationSettings
  uptickSettings: UptickNotificationSettings
  alertPreferences: AlertPreferences
  soundSettings: NotificationSoundSettings
  searchIndex: SearchableSymbolGroup[]
}>()

type ExchangeToggleGroup = 'aggtrade' | 'kline_1m' | 'kline_5m'

const emit = defineEmits<{
  bigTradeChange: [patch: Partial<BigTradeNotificationSettings>]
  bigTradeExchangeToggle: [exchange: 'binance_futures' | 'bybit_linear' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures', value: boolean]
  toggle: [group: ExchangeToggleGroup, exchange: 'binance_futures' | 'bybit_linear' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures', value: boolean]
  aggtadeMinVolumeInput: [value: number]
  aggtradeThresholdInput: [field: 'aggtrade_min_buy_volume_usd' | 'aggtrade_min_sell_volume_usd' | 'aggtrade_min_trades', value: number]
  aggtadeMinPercentInput: [value: number]
  aggtadeSubscribedAssetsChange: [value: string[]]
  aggtadeIgnoredAssetsChange: [value: string[]]
  klineIgnoredAssetsChange: [value: string[]]
  impulseOpenTigerTradeChange: [value: boolean]
  impulseOpenVatagaChange: [value: boolean]
  impulseLinkGroupChange: [value: string]
  impulseOpenCooldownInput: [value: number]
  twapEnabledChange: [value: boolean]
  twapMinNotionalInput: [value: number]
  uptickEnabledChange: [venue: string, value: boolean]
  uptickIgnoredAssetsChange: [value: string[]]
  uptickOpenTigerTradeChange: [value: boolean]
  uptickOpenVatagaChange: [value: boolean]
  uptickLinkGroupChange: [value: string]
  uptickOpenCooldownInput: [value: number]
  alertUptickTgEnabledChange: [value: boolean]
  alertTgEnabledChange: [value: boolean]
  alertTgChartChange: [section: TgChartSection, value: TgChartPreference]
  alertTrendTgEnabledChange: [value: boolean]
  alertTwapTgEnabledChange: [value: boolean]
  alertImpulseTgEnabledChange: [group: ExchangeToggleGroup, value: boolean]
  soundEnabledChange: [value: boolean]
  soundVolumeChange: [value: number]
  soundSelect: [type: NotificationSoundType, soundId: string]
}>()

const impulseSoundsByGroup: Record<ExchangeToggleGroup, { type: NotificationSoundType; label: string }[]> = {
  aggtrade: [
    { type: 'impulse_aggtrade_long', label: 'Звук — Long' },
    { type: 'impulse_aggtrade_short', label: 'Звук — Short' },
  ],
  kline_1m: [
    { type: 'impulse_kline_1m_long', label: 'Звук — Long' },
    { type: 'impulse_kline_1m_short', label: 'Звук — Short' },
  ],
  kline_5m: [
    { type: 'impulse_kline_5m_long', label: 'Звук — Long' },
    { type: 'impulse_kline_5m_short', label: 'Звук — Short' },
  ],
}


const groups: { key: ExchangeToggleGroup; label: string }[] = [
  { key: 'aggtrade', label: 'Импульсы 1сек' },
  { key: 'kline_1m', label: 'Импульсы свечей 1m' },
  { key: 'kline_5m', label: 'Импульсы свечей 5m' },
]

const exchanges: { key: 'binance_futures' | 'bybit_linear' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures'; label: string; icon: string }[] = [
  { key: 'binance_futures', label: 'Binance Futures', icon: binanceIcon },
  { key: 'bybit_linear', label: 'Bybit Futures', icon: bybitIcon },
  { key: 'okx_swap', label: 'OKX Swap', icon: okxIcon },
  { key: 'binance_spot', label: 'Binance Spot', icon: binanceIcon },
  { key: 'bybit_spot', label: 'Bybit Spot', icon: bybitIcon },
  { key: 'okx_spot', label: 'OKX Spot', icon: okxIcon },
  { key: 'gate_futures', label: 'Gate Futures', icon: gateIcon },
  { key: 'gate_spot', label: 'Gate Spot', icon: gateIcon },
  { key: 'aster_futures', label: 'Aster Futures', icon: asterIcon },
  { key: 'aster_spot', label: 'Aster Spot', icon: asterIcon },
  { key: 'bitget_futures', label: 'Bitget Futures', icon: bitgetIcon },
  { key: 'bitget_spot', label: 'Bitget Spot', icon: bitgetIcon },
  { key: 'kucoin_futures', label: 'KuCoin Futures', icon: kucoinIcon },
  { key: 'kucoin_spot', label: 'KuCoin Spot', icon: kucoinIcon },
  { key: 'hyperliquid_futures', label: 'Hyperliquid', icon: hyperliquidIcon },
]

const exchangeOptions: UiTermMultiSelectOption[] = exchanges.map((ex) => ({ value: ex.key, label: ex.label, icon: ex.icon }))

const isOn = (state: object, key: string): boolean =>
  Object.entries(state).some(([name, value]) => name === key && value === true)

const enabledKeys = (options: UiTermMultiSelectOption[], state: object): string[] =>
  options.filter((option) => isOn(state, option.value)).map((option) => option.value)

const changedKeys = <K extends string>(keys: readonly K[], state: object, next: string[]): [K, boolean][] =>
  keys.filter((key) => next.includes(key) !== isOn(state, key)).map((key) => [key, next.includes(key)])

const exchangeKeys = exchanges.map((ex) => ex.key)

const bigTradeExchanges = computed<string[]>(() => enabledKeys(exchangeOptions, props.bigTradeSettings.exchanges))

const onBigTradeExchanges = (next: string[]): void => {
  for (const [key, on] of changedKeys(exchangeKeys, props.bigTradeSettings.exchanges, next)) emit('bigTradeExchangeToggle', key, on)
}

const onImpulseExchanges = (group: ExchangeToggleGroup, next: string[]): void => {
  for (const [key, on] of changedKeys(exchangeKeys, props.alertPreferences[group], next)) emit('toggle', group, key, on)
}

const uptickOptions: UiTermMultiSelectOption[] = UPTICK_VENUES.map((venue) => {
  const meta = exchanges.find((e) => e.key === venue.key)
  return { value: venue.key, label: meta?.label ?? venue.key, icon: meta?.icon }
})

const uptickVenueState = computed<Record<string, boolean>>(() =>
  Object.fromEntries(props.alertPreferences.uptick_venues.map((venue) => [venue, true])))

const onUptickExchanges = (next: string[]): void => {
  for (const [key, on] of changedKeys(uptickOptions.map((option) => option.value), uptickVenueState.value, next)) emit('uptickEnabledChange', key, on)
}


const activeAlertsApi = inject<ActiveAlertsAPI | null>(ACTIVE_ALERTS_KEY, null)
const alertsList = computed<Alert[]>(() => activeAlertsApi?.alerts.value ?? [])

const activeTrendAlertsApi = inject<ActiveTrendAlertsAPI | null>(ACTIVE_TREND_ALERTS_KEY, null)
const trendAlertsList = computed<TrendAlert[]>(() => activeTrendAlertsApi?.alerts.value ?? [])

const formatPrice = (price: number): string => {
  const abs = Math.abs(price)
  if (abs >= 1000) return price.toFixed(2)
  if (abs >= 1) return price.toFixed(4)
  return price.toPrecision(6)
}

const formatDate = (iso: string): string => {
  const date = new Date(iso)
  return date.toLocaleString('ru-RU', {
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

const exchangeIcon = (exchange: string): string => {
  if (exchange === 'binance') return binanceIcon
  if (exchange === 'bybit') return bybitIcon
  if (exchange === 'okx') return okxIcon
  return ''
}

const marketLabel = (market: string): string => {
  if (market === 'futures' || market === 'linear' || market === 'swap') return 'F'
  if (market === 'spot') return 'S'
  return market
}

const onDeleteAlert = (alert: Alert): void => {
  activeAlertsApi?.remove(alert.id)
  apiClient.deleteAlert(alert.id).catch((e) => {
    console.error('delete alert failed', e)
  })
}

const onClearAll = async (): Promise<void> => {
  if (!activeAlertsApi || alertsList.value.length === 0) return
  if (!window.confirm('Удалить все активные алерты?')) return
  try {
    await apiClient.clearAlerts()
    await activeAlertsApi.refresh()
  } catch (e) {
    console.error('clear alerts failed', e)
  }
}

const onDeleteTrendAlert = (alert: TrendAlert): void => {
  activeTrendAlertsApi?.remove(alert.id)
  apiClient.deleteTrendAlert(alert.id).catch((e) => {
    console.error('delete trend alert failed', e)
  })
}

const onClearAllTrendAlerts = async (): Promise<void> => {
  if (!activeTrendAlertsApi || trendAlertsList.value.length === 0) return
  if (!window.confirm('Удалить все активные алерты на трендовых?')) return
  try {
    await apiClient.clearTrendAlerts()
    await activeTrendAlertsApi.refresh()
  } catch (e) {
    console.error('clear trend alerts failed', e)
  }
}

const trendArrow = (direction: TrendAlert['direction']): string =>
  direction === 'cross_up' ? '↗' : '↘'
</script>

<template>
  <div class="app-page__settings-section">
    <div class="app-page__settings-group-title">
      Звук
    </div>
    <div class="app-page__settings-notif-group">
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Звук уведомлений</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.soundSettings.enabled"
          @change="emit('soundEnabledChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <label class="app-page__settings-row app-page__settings-row_sound">
        <span class="app-page__settings-label">Громкость</span>
        <span class="app-page__settings-sound-volume">
          <UiTermSlider
            class="app-page__settings-sound-range"
            :model-value="props.soundSettings.volume"
            :min="0"
            :max="100"
            :step="1"
            :value-label="`${props.soundSettings.volume}%`"
            :disabled="!props.soundSettings.enabled"
            @update:model-value="emit('soundVolumeChange', $event)"
          />
        </span>
      </label>
    </div>

    <div class="app-page__settings-group-title">
      Участники
    </div>
    <div class="app-page__settings-notif-group">
      <div class="app-page__settings-row app-page__settings-row_stack">
        <span class="app-page__settings-label">Биржи</span>
        <UiTermMultiSelect
          :model-value="bigTradeExchanges"
          :options="exchangeOptions"
          placeholder="Биржи не выбраны"
          data-testid="notif-bigtrade-exchanges"
          @update:model-value="onBigTradeExchanges"
        />
      </div>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Мин. объём сделки ($)</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          :value="props.bigTradeSettings.min_notional_usd"
          @change="emit('bigTradeChange', { min_notional_usd: Math.max(BIG_TRADE_MIN_NOTIONAL_USD, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)) })"
        >
      </label>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Мин. движение сделки (%)</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="decimal"
          :value="props.bigTradeSettings.min_move_percent"
          @change="emit('bigTradeChange', { min_move_percent: Math.max(0, Number(($event.target as HTMLInputElement).value) || 0) })"
        >
      </label>
      <div class="app-page__settings-notif-subscribed">
        <SymbolListPicker
          :model-value="props.bigTradeSettings.subscribed_assets"
          :search-index="bigTradeSearchIndex"
          title="Подписаться на монеты"
          :tooltip="subscribeTooltip"
          placeholder="Добавить монету"
          remove-aria-prefix="Убрать из подписки:"
          match-mode="base_asset"
          @update:model-value="emit('bigTradeChange', { subscribed_assets: $event })"
        />
      </div>
      <div class="app-page__settings-notif-subscribed">
        <SymbolListPicker
          :model-value="props.bigTradeSettings.ignored_assets"
          :search-index="bigTradeSearchIndex"
          title="Игнорировать монеты"
          tooltip="Сделки по этим монетам не показываются, даже если монета есть в списке подписки."
          placeholder="Добавить монету"
          remove-aria-prefix="Убрать из игнора:"
          match-mode="base_asset"
          @update:model-value="emit('bigTradeChange', { ignored_assets: $event })"
        />
      </div>
      <div class="app-page__settings-notif-group-label">
        Автоматически открывать монету в терминале
      </div>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">TigerTrade</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.bigTradeSettings.open_tigertrade"
          @change="emit('bigTradeChange', { open_tigertrade: ($event.target as HTMLInputElement).checked })"
        >
      </label>
      <div
        v-if="props.bigTradeSettings.open_tigertrade"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">TigerTrade группа линковки</span>
        <LinkGroupPicker
          :model-value="props.bigTradeSettings.tigertrade_link_group"
          @update:model-value="emit('bigTradeChange', { tigertrade_link_group: $event })"
        />
      </div>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Vataga</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.bigTradeSettings.open_vataga"
          @change="emit('bigTradeChange', { open_vataga: ($event.target as HTMLInputElement).checked })"
        >
      </label>
      <label
        v-if="props.bigTradeSettings.open_tigertrade || props.bigTradeSettings.open_vataga"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">Задержка перед след. открытием (сек)</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          :value="props.bigTradeSettings.open_cooldown_sec"
          @change="emit('bigTradeChange', { open_cooldown_sec: Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)) })"
        >
      </label>
    </div>

    <div class="app-page__settings-group-title">
      Импульсы
    </div>
    <div
      v-for="group in groups"
      :key="group.key"
      class="app-page__settings-notif-group"
    >
      <div class="app-page__settings-notif-group-label">
        {{ group.label }}
      </div>
      <div class="app-page__settings-row app-page__settings-row_stack">
        <span class="app-page__settings-label">Биржи</span>
        <UiTermMultiSelect
          :model-value="enabledKeys(exchangeOptions, props.alertPreferences[group.key])"
          :options="exchangeOptions"
          placeholder="Биржи не выбраны"
          :data-testid="`notif-impulse-exchanges-${group.key}`"
          @update:model-value="onImpulseExchanges(group.key, $event)"
        />
      </div>
      <label
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label app-page__settings-label_with-icon">
          Мин. объём по направлению, $
          <UiTermHint text="Сколько за секунду импульса покупали сверх продаж (на росте) или продавали сверх покупок (на падении). Отсекает движения по пустому стакану: при 0 приходят все импульсы, включая проливы, за которыми не было реального потока." />
        </span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          min="0"
          step="1"
          :value="props.alertPreferences.aggtrade_min_volume_usd"
          @change="emit('aggtadeMinVolumeInput', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        >
      </label>
      <label
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">Мин. объём покупок, $</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          :value="props.alertPreferences.aggtrade_min_buy_volume_usd"
          @change="emit('aggtradeThresholdInput', 'aggtrade_min_buy_volume_usd', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        >
      </label>
      <label
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">Мин. объём продаж, $</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          :value="props.alertPreferences.aggtrade_min_sell_volume_usd"
          @change="emit('aggtradeThresholdInput', 'aggtrade_min_sell_volume_usd', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        >
      </label>
      <label
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">Мин. число сделок</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          :value="props.alertPreferences.aggtrade_min_trades"
          @change="emit('aggtradeThresholdInput', 'aggtrade_min_trades', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        >
      </label>
      <label
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">Мин. процент движения (%)</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="decimal"
          min="1"
          :value="props.alertPreferences.aggtrade_min_percent"
          @change="emit('aggtadeMinPercentInput', Math.max(1, Number(($event.target as HTMLInputElement).value) || 0))"
        >
      </label>
      <div
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-notif-subscribed"
      >
        <SymbolListPicker
          :model-value="props.alertPreferences.aggtrade_assets"
          :search-index="props.searchIndex"
          title="Подписаться на монеты"
          tooltip="Если список пуст — уведомления приходят по всем монетам. Если в списке есть монеты — только по ним."
          placeholder="Добавить монету"
          remove-aria-prefix="Убрать из подписки:"
          match-mode="base_asset"
          @update:model-value="emit('aggtadeSubscribedAssetsChange', $event)"
        />
      </div>
      <div
        v-if="group.key === 'aggtrade'"
        class="app-page__settings-notif-subscribed"
      >
        <SymbolListPicker
          :model-value="props.alertPreferences.aggtrade_ignored_assets"
          :search-index="props.searchIndex"
          title="Игнорировать монеты"
          tooltip="Уведомления по этим монетам не приходят, даже если монета есть в списке подписки."
          placeholder="Добавить монету"
          remove-aria-prefix="Убрать из игнора:"
          match-mode="base_asset"
          @update:model-value="emit('aggtadeIgnoredAssetsChange', $event)"
        />
      </div>
      <template v-if="group.key === 'aggtrade'">
        <div class="app-page__settings-notif-group-label">
          Автоматически открывать монету в терминале
        </div>
        <label class="app-page__settings-row">
          <span class="app-page__settings-label">TigerTrade</span>
          <input
            class="app-page__settings-checkbox"
            type="checkbox"
            :checked="settings.aggtrade_open_tigertrade"
            @change="emit('impulseOpenTigerTradeChange', ($event.target as HTMLInputElement).checked)"
          >
        </label>
        <div
          v-if="settings.aggtrade_open_tigertrade"
          class="app-page__settings-row"
        >
          <span class="app-page__settings-label">TigerTrade группа линковки</span>
          <LinkGroupPicker
            :model-value="settings.aggtrade_tigertrade_link_group"
            @update:model-value="emit('impulseLinkGroupChange', $event)"
          />
        </div>
        <label class="app-page__settings-row">
          <span class="app-page__settings-label">Vataga</span>
          <input
            class="app-page__settings-checkbox"
            type="checkbox"
            :checked="settings.aggtrade_open_vataga"
            @change="emit('impulseOpenVatagaChange', ($event.target as HTMLInputElement).checked)"
          >
        </label>
        <label
          v-if="settings.aggtrade_open_tigertrade || settings.aggtrade_open_vataga"
          class="app-page__settings-row"
        >
          <span class="app-page__settings-label">Задержка перед след. открытием (сек)</span>
          <input
            class="app-page__settings-input"
            type="text"
            inputmode="numeric"
            pattern="[0-9]*"
            min="0"
            step="1"
            :value="settings.aggtrade_open_cooldown_sec"
            @change="emit('impulseOpenCooldownInput', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
          >
        </label>
      </template>
      <div
        v-if="group.key !== 'aggtrade'"
        class="app-page__settings-notif-subscribed"
      >
        <SymbolListPicker
          :model-value="props.alertPreferences.kline_ignored_assets"
          :search-index="props.searchIndex"
          title="Игнорировать монеты"
          tooltip="Уведомления по этим монетам не приходят. Список общий для импульсов свечей 1m и 5m."
          placeholder="Добавить монету"
          remove-aria-prefix="Убрать из игнора:"
          match-mode="base_asset"
          @update:model-value="emit('klineIgnoredAssetsChange', $event)"
        />
      </div>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Получать уведомления в Telegram</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.alertPreferences[group.key].tg_enabled"
          @change="emit('alertImpulseTgEnabledChange', group.key, ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <AppSettingsTgChartRow
        v-if="props.alertPreferences[group.key].tg_enabled"
        :model-value="props.alertPreferences.tg_charts[group.key]"
        :test-id="`tg-chart-${group.key}`"
        @update:model-value="emit('alertTgChartChange', group.key, $event)"
      />
      <div
        v-for="sound in impulseSoundsByGroup[group.key]"
        :key="sound.type"
        class="app-page__settings-row app-page__settings-row_sound"
      >
        <span class="app-page__settings-label">{{ sound.label }}</span>
        <SoundPicker
          :model-value="props.soundSettings.sounds[sound.type]"
          :preview-volume="props.soundSettings.volume"
          @update:model-value="emit('soundSelect', sound.type, $event)"
        />
      </div>
    </div>

    <div class="app-page__settings-group-title">
      Аптики
    </div>
    <div class="app-page__settings-notif-group">
      <div class="app-page__settings-row app-page__settings-row_stack">
        <span class="app-page__settings-label">Биржи</span>
        <UiTermMultiSelect
          :model-value="enabledKeys(uptickOptions, uptickVenueState)"
          :options="uptickOptions"
          placeholder="Биржи не выбраны"
          data-testid="notif-uptick-exchanges"
          @update:model-value="onUptickExchanges"
        />
      </div>
      <div class="app-page__settings-notif-subscribed">
        <SymbolListPicker
          :model-value="props.alertPreferences.uptick_ignored_assets"
          :search-index="props.searchIndex"
          title="Игнорировать монеты"
          tooltip="Уведомления об аптиках по этим монетам не приходят."
          placeholder="Добавить монету"
          remove-aria-prefix="Убрать из игнора:"
          match-mode="base_asset"
          @update:model-value="emit('uptickIgnoredAssetsChange', $event)"
        />
      </div>
      <div class="app-page__settings-notif-group-label">
        Автоматически открывать монету в терминале
      </div>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">TigerTrade</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.uptickSettings.openTigerTrade"
          @change="emit('uptickOpenTigerTradeChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <div
        v-if="props.uptickSettings.openTigerTrade"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">TigerTrade группа линковки</span>
        <LinkGroupPicker
          :model-value="props.uptickSettings.tigerTradeLinkGroup"
          @update:model-value="emit('uptickLinkGroupChange', $event)"
        />
      </div>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Vataga</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.uptickSettings.openVataga"
          @change="emit('uptickOpenVatagaChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <label
        v-if="props.uptickSettings.openTigerTrade || props.uptickSettings.openVataga"
        class="app-page__settings-row"
      >
        <span class="app-page__settings-label">Задержка перед след. открытием (сек)</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          min="0"
          step="1"
          :value="props.uptickSettings.openCooldownSec"
          @change="emit('uptickOpenCooldownInput', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        >
      </label>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Получать уведомления в Telegram</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.alertPreferences.uptick_tg_enabled"
          @change="emit('alertUptickTgEnabledChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <AppSettingsTgChartRow
        v-if="props.alertPreferences.uptick_tg_enabled"
        :model-value="props.alertPreferences.tg_charts['uptick']"
        test-id="tg-chart-uptick"
        @update:model-value="emit('alertTgChartChange', 'uptick', $event)"
      />
      <div class="app-page__settings-row app-page__settings-row_sound">
        <span class="app-page__settings-label">Звук</span>
        <SoundPicker
          :model-value="props.soundSettings.sounds.uptick"
          :preview-volume="props.soundSettings.volume"
          @update:model-value="emit('soundSelect', 'uptick', $event)"
        />
      </div>
    </div>

    <div class="app-page__settings-group-title">
      TWAP
    </div>
    <div class="app-page__settings-notif-group">
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">HyperLiquid</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.twapSettings.enabled"
          @change="emit('twapEnabledChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Мин. объём TWAP ($)</span>
        <input
          class="app-page__settings-input"
          type="text"
          inputmode="numeric"
          pattern="[0-9]*"
          min="0"
          step="1"
          :value="props.twapSettings.min_total_ntl_usd"
          @change="emit('twapMinNotionalInput', Math.max(0, Math.floor(Number(($event.target as HTMLInputElement).value) || 0)))"
        >
      </label>
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Получать уведомления в Telegram</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.alertPreferences.twap_tg_enabled"
          @change="emit('alertTwapTgEnabledChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <div class="app-page__settings-row app-page__settings-row_sound">
        <span class="app-page__settings-label">Звук</span>
        <SoundPicker
          :model-value="props.soundSettings.sounds.twap"
          :preview-volume="props.soundSettings.volume"
          @update:model-value="emit('soundSelect', 'twap', $event)"
        />
      </div>
    </div>

    <div class="app-page__settings-alerts-header">
      <span class="app-page__settings-group-title">Ценовые алерты</span>
      <button
        v-if="alertsList.length > 0"
        type="button"
        class="app-page__settings-alerts-clear"
        @click="onClearAll"
      >
        Очистить
      </button>
    </div>
    <div class="app-page__settings-notif-group">
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Получать уведомления в Telegram</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.alertPreferences.tg_enabled"
          @change="emit('alertTgEnabledChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <AppSettingsTgChartRow
        v-if="props.alertPreferences.tg_enabled"
        :model-value="props.alertPreferences.tg_charts['price']"
        test-id="tg-chart-price"
        @update:model-value="emit('alertTgChartChange', 'price', $event)"
      />
      <div class="app-page__settings-row app-page__settings-row_sound">
        <span class="app-page__settings-label">Звук</span>
        <SoundPicker
          :model-value="props.soundSettings.sounds.alert"
          :preview-volume="props.soundSettings.volume"
          @update:model-value="emit('soundSelect', 'alert', $event)"
        />
      </div>
    </div>
    <div class="app-page__settings-notif-group">
      <div
        v-if="alertsList.length === 0"
        class="app-page__settings-alerts-empty"
      >
        Нет активных алертов
      </div>
      <div
        v-for="alert in alertsList"
        :key="alert.id"
        class="app-page__settings-alert-row"
      >
        <span
          v-if="exchangeIcon(alert.exchange)"
          class="app-page__settings-alert-exchange"
        >
          <img
            class="app-page__settings-notif-exchange-icon"
            :src="exchangeIcon(alert.exchange)"
            :alt="alert.exchange"
            draggable="false"
          >
        </span>
        <span class="app-page__settings-alert-market">{{ marketLabel(alert.market) }}</span>
        <span class="app-page__settings-alert-symbol">{{ alert.symbol }}</span>
        <span class="app-page__settings-alert-price">${{ formatPrice(alert.price) }}</span>
        <span class="app-page__settings-alert-date">{{ formatDate(alert.created_at) }}</span>
        <button
          type="button"
          class="app-page__settings-alert-delete"
          aria-label="Удалить алерт"
          @click="onDeleteAlert(alert)"
        >
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5">
            <path d="M3 5h10M6 5V3h4v2M5 5l1 9h4l1-9" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </button>
      </div>
    </div>

    <div class="app-page__settings-alerts-header">
      <span class="app-page__settings-group-title">Алерты на трендовые</span>
      <button
        v-if="trendAlertsList.length > 0"
        type="button"
        class="app-page__settings-alerts-clear"
        @click="onClearAllTrendAlerts"
      >
        Очистить
      </button>
    </div>
    <div class="app-page__settings-notif-group">
      <label class="app-page__settings-row">
        <span class="app-page__settings-label">Получать уведомления в Telegram</span>
        <input
          class="app-page__settings-checkbox"
          type="checkbox"
          :checked="props.alertPreferences.trend_tg_enabled"
          @change="emit('alertTrendTgEnabledChange', ($event.target as HTMLInputElement).checked)"
        >
      </label>
      <AppSettingsTgChartRow
        v-if="props.alertPreferences.trend_tg_enabled"
        :model-value="props.alertPreferences.tg_charts['trend']"
        test-id="tg-chart-trend"
        @update:model-value="emit('alertTgChartChange', 'trend', $event)"
      />
    </div>
    <div class="app-page__settings-notif-group">
      <div
        v-if="trendAlertsList.length === 0"
        class="app-page__settings-alerts-empty"
      >
        Нет активных алертов
      </div>
      <div
        v-for="alert in trendAlertsList"
        :key="alert.id"
        class="app-page__settings-trend-alert-row"
      >
        <span
          v-if="exchangeIcon(alert.exchange)"
          class="app-page__settings-alert-exchange"
        >
          <img
            class="app-page__settings-notif-exchange-icon"
            :src="exchangeIcon(alert.exchange)"
            :alt="alert.exchange"
            draggable="false"
          >
        </span>
        <span class="app-page__settings-alert-market">{{ marketLabel(alert.market) }}</span>
        <span class="app-page__settings-alert-symbol">{{ alert.symbol }}</span>
        <span
          class="app-page__settings-trend-alert-arrow"
          :class="alert.direction === 'cross_up' ? 'app-page__settings-trend-alert-arrow_up' : 'app-page__settings-trend-alert-arrow_down'"
        >{{ trendArrow(alert.direction) }}</span>
        <span class="app-page__settings-alert-date">{{ formatDate(alert.created_at) }}</span>
        <button
          type="button"
          class="app-page__settings-alert-delete"
          aria-label="Удалить алерт"
          @click="onDeleteTrendAlert(alert)"
        >
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5">
            <path d="M3 5h10M6 5V3h4v2M5 5l1 9h4l1-9" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </button>
      </div>
    </div>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__settings-group-title {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-text);
    margin-bottom: 4px;
  }

  & .app-page__settings-notif-group {
    display: grid;
    gap: 6px;
    padding: 8px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--app-surface), var(--app-contrast) 2%);
  }

  & .app-page__settings-notif-group-label {
    font-size: 12px;
    color: var(--app-muted);
    font-weight: 500;
  }

  & .app-page__settings-notif-subscribed {
    margin-top: 4px;
  }

  & .app-page__settings-label_with-icon {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  & .app-page__settings-notif-exchange-icon {
    width: 16px;
    height: 16px;
    flex-shrink: 0;
  }

  & .app-page__settings-sound-volume {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    width: 100%;
  }

  & .app-page__settings-sound-range {
    --ui-term-slider-value-size: 12px;
    flex: 1 1 auto;
    min-width: 0;
  }

  & .app-page__settings-alerts-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-top: 12px;
    margin-bottom: 4px;
  }

  & .app-page__settings-alerts-clear {
    padding: 2px 8px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    background: none;
    color: var(--app-muted);
    font-size: 0.72rem;
    cursor: pointer;

    &:hover {
      color: var(--app-text);
      border-color: var(--app-text);
    }
  }

  & .app-page__settings-alerts-empty {
    font-size: 12px;
    color: var(--app-muted);
    padding: 6px 0;
  }

  & .app-page__settings-alert-row {
    display: grid;
    grid-template-columns: 22px auto 1fr auto auto 24px;
    align-items: center;
    gap: 8px;
    padding: 4px 0;
    font-size: 12px;
    font-family: var(--app-font-mono, monospace);
    font-variant-numeric: tabular-nums;
    color: var(--app-text);

    & + & {
      border-top: 1px solid var(--grid-separator-color);
    }
  }

  & .app-page__settings-alert-exchange {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    background: rgba(0, 0, 0, 0.35);
    border-radius: var(--app-radius-sm);
  }

  & .app-page__settings-alert-market {
    font-weight: 600;
    color: color-mix(in srgb, var(--app-text), var(--app-muted) 40%);
    letter-spacing: 0.04em;
  }

  & .app-page__settings-alert-symbol {
    font-weight: 700;
    letter-spacing: 0.04em;
  }

  & .app-page__settings-alert-price {
    color: #f59e0b;
    font-weight: 600;
  }

  & .app-page__settings-alert-date {
    color: var(--app-muted);
    font-size: 11px;
  }

  & .app-page__settings-trend-alert-row {
    display: grid;
    grid-template-columns: 22px auto 1fr auto auto 24px;
    align-items: center;
    gap: 8px;
    padding: 4px 0;
    font-size: 12px;
    font-family: var(--app-font-mono, monospace);
    font-variant-numeric: tabular-nums;
    color: var(--app-text);

    & + & {
      border-top: 1px solid var(--grid-separator-color);
    }
  }

  & .app-page__settings-trend-alert-arrow {
    font-weight: 700;
    font-size: 14px;
    line-height: 1;
  }

  & .app-page__settings-trend-alert-arrow_up {
    color: #22c55e;
  }

  & .app-page__settings-trend-alert-arrow_down {
    color: #ef4444;
  }

  & .app-page__settings-alert-delete {
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    background: none;
    color: var(--app-muted);
    cursor: pointer;

    &:hover {
      color: rgb(239, 68, 68);
    }

    svg {
      width: 14px;
      height: 14px;
    }
  }
}
</style>
