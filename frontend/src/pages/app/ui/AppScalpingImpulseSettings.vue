<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  UiTermButton,
  UiTermHint,
  UiTermModal,
  UiTermNumberInput,
  UiTermSelect,
  UiTermSlider,
  UiTermSwitch,
  UiTermTextInput,
  UiTermTooltip,
  type UiTermSelectOption,
} from '@/shared/ui/terminal'
import ScalpingAssetFilterRows from './ScalpingAssetFilterRows.vue'
import ScalpingExchangeSelect from './ScalpingExchangeSelect.vue'
import type { Exchange } from '@/shared/api'
import LinkGroupPicker from './LinkGroupPicker.vue'
import SoundPicker from './SoundPicker.vue'
import { useSpeech, voiceId } from '@/shared/composables'
import { buildImpulseSpeechSample, buildImpulseSpeechSampleParts } from '../model/scalping/impulseSpeech'
import { MERGE_EXCHANGE_OPTIONS } from '../model/eventFeedConfig'
import { useScalpingImpulseSettings, type ScalpingImpulseExchanges, type ScalpingImpulseKind } from '../model/scalping/useScalpingImpulseSettings'
import { SERVER_IMPULSE_MIN_PERCENT } from '../model/impulseThresholds'
import { BIG_TRADE_MIN_NOTIONAL_USD } from '@/shared/composables/useBigTradeNotificationSettings'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { createDraft, commitDraft, resetDraft } = useScalpingImpulseSettings()
const settings = ref(createDraft())

watch(() => props.open, (open) => {
  if (open) settings.value = createDraft()
}, { immediate: true })

const save = (): void => {
  commitDraft(settings.value)
  emit('close')
}
const exchanges = [
  { key: 'binance_futures', label: 'Binance Futures' },
  { key: 'binance_spot', label: 'Binance Spot' },
  { key: 'bybit_linear', label: 'Bybit Futures' },
  { key: 'bybit_spot', label: 'Bybit Spot' },
  { key: 'okx_swap', label: 'OKX Swap' },
  { key: 'okx_spot', label: 'OKX Spot' },
  { key: 'gate_futures', label: 'Gate Futures' },
  { key: 'gate_spot', label: 'Gate Spot' },
  { key: 'aster_futures', label: 'Aster Futures' },
  { key: 'aster_spot', label: 'Aster Spot' },
  { key: 'bitget_futures', label: 'Bitget Futures' },
  { key: 'bitget_spot', label: 'Bitget Spot' },
  { key: 'kucoin_futures', label: 'KuCoin Futures' },
  { key: 'kucoin_spot', label: 'KuCoin Spot' },
  { key: 'hyperliquid_futures', label: 'Hyperliquid' },
] as const

const cardKey = (key: keyof ScalpingImpulseExchanges): Exchange => (key === 'bybit_linear' ? 'bybit_futures' : key)

const cardExchanges: readonly Exchange[] = exchanges.map((item) => cardKey(item.key))

const selectedExchanges = computed<string[]>({
  get: () => (exchanges.every((item) => settings.value.exchanges[item.key])
    ? []
    : exchanges.filter((item) => settings.value.exchanges[item.key]).map((item) => cardKey(item.key))),
  set: (value) => {
    for (const item of exchanges) settings.value.exchanges[item.key] = value.length === 0 || value.includes(cardKey(item.key))
  },
})

const onMergePrimaryChange = (value: string): void => {
  const exchange = exchanges.find((item) => item.key === value)
  if (exchange) settings.value.merge.primary_exchange = exchange.key
}

const onMergeWindowChange = (value: number | null): void => {
  if (value !== null && Number.isFinite(value) && value > 0) settings.value.merge.window_sec = value
}

const groups = [
  {
    label: '1 секунда',
    enabled: 'sec1_enabled',
    percent: 'sec1_min_percent',
    kind: 'sec1',
  },
  {
    label: '1 минута',
    enabled: 'min1_enabled',
    percent: 'min1_min_percent',
    kind: 'min1',
  },
  {
    label: '5 минут',
    enabled: 'min5_enabled',
    percent: 'min5_min_percent',
    kind: 'min5',
  },
  {
    label: 'Участник (крупная сделка)',
    enabled: 'bigtrade_enabled',
    percent: 'bigtrade_min_percent',
    kind: 'bigtrade',
  },
] as const

const autoOpenKinds = [
  { key: 'sec1', label: '1 секунда' },
  { key: 'min1', label: '1 минута' },
  { key: 'min5', label: '5 минут' },
  { key: 'bigtrade', label: 'Участник (крупная сделка)' },
] as const

const onPercent = (kind: ScalpingImpulseKind, value: number | null, fallback: number): number => {
  const min = SERVER_IMPULSE_MIN_PERCENT[kind]
  if (value === null || !Number.isFinite(value)) return fallback
  return Math.max(min, value)
}

const onNumber = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : value

const onBigTradeVolume = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) ? fallback : Math.max(BIG_TRADE_MIN_NOTIONAL_USD, value)

const { isSupported: isSpeechSupported, voices, speak, cancel } = useSpeech()

const voiceOptions = computed<UiTermSelectOption[]>(() => [
  { value: '', label: 'Системный по умолчанию' },
  ...voices.value.map((voice, index) => {
    const twins = voices.value.filter((item) => item.name === voice.name)
    const variant = twins.length > 1 ? ` · вариант ${twins.indexOf(voice) + 1}` : ''
    return {
      value: voiceId(voice, index),
      label: `${voice.name} · ${voice.lang}${voice.localService ? '' : ' · онлайн'}${variant}`,
    }
  }),
])

const speechSample = computed<string>(() => buildImpulseSpeechSample(settings.value.voice_template))

const previewVoice = (): void => {
  cancel()
  speak({
    parts: buildImpulseSpeechSampleParts(settings.value.voice_template),
    voiceUri: settings.value.voice_uri,
    rate: settings.value.voice_rate,
    volume: settings.value.voice_volume / 100,
  })
}

const onRate = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) ? fallback : Math.min(2, Math.max(0.5, value))

const onVolume = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) ? fallback : Math.min(100, Math.max(0, Math.round(value)))

const onCooldown = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : Math.floor(value)
</script>

<template>
  <UiTermModal
    :open="open"
    title="Настройки импульсов/участника"
    width="640px"
    @close="emit('close')"
  >
    <div class="scalping-settings">
      <p class="scalping-settings__intro">
        Только для блока «Импульсы» в разделе «Скальпинг».
      </p>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Биржи</h4>
        <ScalpingExchangeSelect
          v-model="selectedExchanges"
          :exchanges="cardExchanges"
        />
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Монеты</h4>
        <div class="scalping-settings__rows">
          <ScalpingAssetFilterRows
            v-model:only-assets="settings.only_assets"
            v-model:ignored-assets="settings.ignored_assets"
            only-hint="Импульсы и участники только по выбранным монетам. Пусто — все монеты."
            ignored-hint="Импульсы этих монет не попадут в ленту и очередь графиков этого блока."
          />
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Условия уведомлений</h4>
        <div class="scalping-settings__timeframes">
          <div
            v-for="group in groups"
            :key="group.enabled"
            class="scalping-settings__card"
            :class="{ 'scalping-settings__card_enabled': settings[group.enabled] }"
          >
            <UiTermSwitch
              :model-value="settings[group.enabled]"
              :label="group.label"
              @update:model-value="settings[group.enabled] = $event"
            />
            <label class="scalping-settings__field">
              <span>Движение от, %<template v-if="SERVER_IMPULSE_MIN_PERCENT[group.kind] > 0"> (мин. {{ SERVER_IMPULSE_MIN_PERCENT[group.kind] }})</template></span>
              <UiTermNumberInput
                :model-value="settings[group.percent]"
                :min="SERVER_IMPULSE_MIN_PERCENT[group.kind]"
                :step="0.5"
                :disabled="!settings[group.enabled]"
                align="left"
                @update:model-value="settings[group.percent] = onPercent(group.kind, $event, settings[group.percent])"
              />
            </label>
            <label
              v-if="group.enabled === 'sec1_enabled'"
              class="scalping-settings__field"
            >
              <span class="scalping-settings__label">
                Объём по направлению от, $
                <UiTermHint text="Сколько за секунду импульса покупали сверх продаж (на росте) или продавали сверх покупок (на падении). Отсекает движения по пустому стакану: при 0 показываются все импульсы, включая проливы, за которыми не было реального потока." />
              </span>
              <UiTermNumberInput
                :model-value="settings.sec1_min_volume_usd"
                :min="0"
                :step="10000"
                :disabled="!settings.sec1_enabled"
                align="left"
                @update:model-value="settings.sec1_min_volume_usd = onNumber($event, settings.sec1_min_volume_usd)"
              />
            </label>
            <label
              v-if="group.enabled === 'sec1_enabled'"
              class="scalping-settings__field"
            >
              <span>Объём покупок от, $</span>
              <UiTermNumberInput
                :model-value="settings.sec1_min_buy_volume_usd"
                :min="0"
                :step="10000"
                :disabled="!settings.sec1_enabled"
                align="left"
                @update:model-value="settings.sec1_min_buy_volume_usd = onNumber($event, settings.sec1_min_buy_volume_usd)"
              />
            </label>
            <label
              v-if="group.enabled === 'sec1_enabled'"
              class="scalping-settings__field"
            >
              <span>Объём продаж от, $</span>
              <UiTermNumberInput
                :model-value="settings.sec1_min_sell_volume_usd"
                :min="0"
                :step="10000"
                :disabled="!settings.sec1_enabled"
                align="left"
                @update:model-value="settings.sec1_min_sell_volume_usd = onNumber($event, settings.sec1_min_sell_volume_usd)"
              />
            </label>
            <label
              v-if="group.enabled === 'sec1_enabled'"
              class="scalping-settings__field"
            >
              <span>Сделок от</span>
              <UiTermNumberInput
                :model-value="settings.sec1_min_trades"
                :min="0"
                :step="10"
                :disabled="!settings.sec1_enabled"
                align="left"
                @update:model-value="settings.sec1_min_trades = onNumber($event, settings.sec1_min_trades)"
              />
            </label>
            <div
              v-if="group.enabled === 'bigtrade_enabled'"
              class="scalping-settings__grid"
            >
              <label class="scalping-settings__field">
                <span>Объём сделки фьюч от, $</span>
                <UiTermNumberInput
                  :model-value="settings.bigtrade_min_volume_usd_futures"
                  :min="BIG_TRADE_MIN_NOTIONAL_USD"
                  :step="5000"
                  :disabled="!settings.bigtrade_enabled"
                  align="left"
                  @update:model-value="settings.bigtrade_min_volume_usd_futures = onBigTradeVolume($event, settings.bigtrade_min_volume_usd_futures)"
                />
              </label>
              <label class="scalping-settings__field">
                <span>Объём сделки спот от, $</span>
                <UiTermNumberInput
                  :model-value="settings.bigtrade_min_volume_usd_spot"
                  :min="BIG_TRADE_MIN_NOTIONAL_USD"
                  :step="1000"
                  :disabled="!settings.bigtrade_enabled"
                  align="left"
                  @update:model-value="settings.bigtrade_min_volume_usd_spot = onBigTradeVolume($event, settings.bigtrade_min_volume_usd_spot)"
                />
              </label>
            </div>
            <p
              v-if="group.enabled === 'bigtrade_enabled'"
              class="scalping-settings__hint"
            >
              Минимум {{ BIG_TRADE_MIN_NOTIONAL_USD }} $ — ниже крупные сделки не публикуются.
            </p>
          </div>
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Звук и озвучка</h4>
        <UiTermSwitch
          :model-value="settings.sound_enabled"
          label="Звук событий ленты"
          @update:model-value="settings.sound_enabled = $event"
        />
        <div class="scalping-settings__field">
          <span>Сигнал</span>
          <SoundPicker
            :model-value="settings.sound_id"
            @update:model-value="settings.sound_id = $event"
          />
        </div>
        <UiTermSwitch
          :model-value="settings.voice_enabled"
          label="Проговаривать событие голосом"
          :disabled="!isSpeechSupported"
          @update:model-value="settings.voice_enabled = $event"
        />
        <p
          v-if="!isSpeechSupported"
          class="scalping-settings__hint"
        >
          Браузер не поддерживает синтез речи.
        </p>
        <p
          v-else-if="voices.length === 0"
          class="scalping-settings__hint"
        >
          В системе нет русских голосов — озвучка будет читать голосом по умолчанию или молчать. Установите русский голос в настройках системы.
        </p>
        <template v-else>
          <div class="scalping-settings__grid">
            <div class="scalping-settings__field">
              <span>Голос</span>
              <UiTermSelect
                :model-value="settings.voice_uri"
                :options="voiceOptions"
                :disabled="!settings.voice_enabled"
                @update:model-value="settings.voice_uri = $event"
              />
            </div>
            <div class="scalping-settings__field">
              <span>Скорость</span>
              <UiTermSlider
                :model-value="settings.voice_rate"
                :min="0.5"
                :max="2"
                :step="0.1"
                :value-label="`${settings.voice_rate.toFixed(1)}x`"
                :disabled="!settings.voice_enabled"
                @update:model-value="settings.voice_rate = onRate($event, settings.voice_rate)"
              />
            </div>
          </div>
          <div class="scalping-settings__grid">
            <div class="scalping-settings__field">
              <span>Громкость голоса</span>
              <UiTermSlider
                :model-value="settings.voice_volume"
                :min="0"
                :max="100"
                :step="5"
                :value-label="`${settings.voice_volume}%`"
                :disabled="!settings.voice_enabled"
                @update:model-value="settings.voice_volume = onVolume($event, settings.voice_volume)"
              />
            </div>
          </div>
          <label class="scalping-settings__field">
            <span>Шаблон фразы</span>
            <UiTermTextInput
              :model-value="settings.voice_template"
              :disabled="!settings.voice_enabled"
              @update:model-value="settings.voice_template = $event"
            />
          </label>
          <div class="scalping-settings__preview">
            <UiTermButton
              :disabled="!settings.voice_enabled"
              @click="previewVoice"
            >
              Проверить
            </UiTermButton>
            <span class="scalping-settings__preview-text">{{ speechSample }}</span>
          </div>
          <p class="scalping-settings__hint">
            Плейсхолдеры: {coin}, {sign}, {percent}, {direction}, {tf}, {exchange}
          </p>
        </template>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Автооткрытие в терминале</h4>
        <div class="scalping-settings__auto-open">
          <UiTermSwitch
            v-for="kind in autoOpenKinds"
            :key="kind.key"
            :model-value="settings.auto_open[kind.key]"
            :label="kind.label"
            @update:model-value="settings.auto_open[kind.key] = $event"
          />
        </div>
        <p class="scalping-settings__hint">
          Монета открывается в терминале, когда в ленту блока приходит импульс выбранного типа.
        </p>
        <div class="scalping-settings__auto-open">
          <UiTermSwitch
            :model-value="settings.open_tigertrade"
            label="TigerTrade"
            @update:model-value="settings.open_tigertrade = $event"
          />
          <UiTermSwitch
            :model-value="settings.open_vataga"
            label="Vataga"
            @update:model-value="settings.open_vataga = $event"
          />
        </div>
        <div class="scalping-settings__grid">
          <div
            v-if="settings.open_tigertrade"
            class="scalping-settings__field"
          >
            <span>TigerTrade группа линковки</span>
            <LinkGroupPicker
              :model-value="settings.tigertrade_link_group"
              @update:model-value="settings.tigertrade_link_group = $event"
            />
          </div>
          <label
            v-if="settings.open_tigertrade || settings.open_vataga"
            class="scalping-settings__field"
          >
            <span>Задержка перед след. открытием, с</span>
            <UiTermNumberInput
              :model-value="settings.open_cooldown_sec"
              :min="0"
              :step="1"
              align="left"
              @update:model-value="settings.open_cooldown_sec = onCooldown($event, settings.open_cooldown_sec)"
            />
          </label>
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Склейка событий</h4>
        <UiTermSwitch
          :model-value="settings.merge.enabled"
          label="Склеивать одинаковые импульсы с разных бирж"
          @update:model-value="settings.merge.enabled = $event"
        />
        <p class="scalping-settings__hint">
          Импульсы одной монеты с одинаковым ТФ и направлением объединяются в одну строку.
        </p>
        <div class="scalping-settings__grid">
          <label class="scalping-settings__field">
            <span>Окно склейки, с</span>
            <UiTermNumberInput
              :model-value="settings.merge.window_sec"
              :min="0.1"
              :step="0.5"
              :disabled="!settings.merge.enabled"
              align="left"
              @update:model-value="onMergeWindowChange"
            />
          </label>
          <div class="scalping-settings__field">
            <span>Приоритетная биржа</span>
            <UiTermSelect
              :model-value="settings.merge.primary_exchange"
              :options="MERGE_EXCHANGE_OPTIONS"
              :disabled="!settings.merge.enabled"
              @update:model-value="onMergePrimaryChange"
            />
          </div>
        </div>
        <p class="scalping-settings__hint">
          Значения и график берутся с приоритетной биржи, если от неё пришёл импульс.
        </p>
      </section>
    </div>
    <template #footer>
      <div class="scalping-settings__footer">
        <UiTermTooltip
          text="Вернуть настройки блока к значениям по умолчанию"
          placement="top-start"
        >
          <UiTermButton @click="resetDraft(settings)">
            Сбросить
          </UiTermButton>
        </UiTermTooltip>
        <div class="scalping-settings__actions">
          <UiTermButton @click="emit('close')">Отмена</UiTermButton>
          <UiTermButton tone="primary" @click="save">Сохранить</UiTermButton>
        </div>
      </div>
    </template>
  </UiTermModal>
</template>
