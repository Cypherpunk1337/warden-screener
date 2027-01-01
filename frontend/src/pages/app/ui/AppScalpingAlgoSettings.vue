<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  UiTermButton,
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
import { buildAlgoSpeechSample, buildAlgoSpeechSampleParts } from '../model/scalping/algoSpeech'
import {
  MAX_SERIES_INTERVAL_SEC,
  MIN_PRINT_NOTIONAL_USD,
  MIN_SERIES_INTERVAL_SEC,
  MIN_SERIES_PRINTS,
  useScalpingAlgoSettings,
} from '../model/scalping/useScalpingAlgoSettings'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const { createDraft, commitDraft, resetDraft } = useScalpingAlgoSettings()
const settings = ref(createDraft())

watch(() => props.open, (open) => {
  if (open) settings.value = createDraft()
}, { immediate: true })

const rhythmEnabled = computed<boolean>(() => settings.value.pattern_p_enabled || settings.value.pattern_g_enabled)

const save = (): void => {
  commitDraft(settings.value)
  emit('close')
}

const ALGO_EXCHANGES: readonly Exchange[] = [
  'binance_futures', 'binance_spot', 'bybit_futures', 'bybit_spot', 'okx_swap', 'okx_spot',
  'gate_futures', 'gate_spot', 'aster_futures', 'aster_spot', 'bitget_futures', 'bitget_spot',
  'kucoin_futures', 'kucoin_spot', 'hyperliquid_futures',
]

const SIDE_OPTIONS: UiTermSelectOption[] = [
  { value: 'all', label: 'Покупки и продажи' },
  { value: 'buy', label: 'Только покупки' },
  { value: 'sell', label: 'Только продажи' },
]

const onSideChange = (value: string): void => {
  settings.value.sides = value === 'buy' || value === 'sell' ? value : 'all'
}

const onNumber = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : value

const onInteger = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : Math.floor(value)

const onInterval = (value: number | null, fallback: number): number =>
  Math.min(MAX_SERIES_INTERVAL_SEC, Math.max(MIN_SERIES_INTERVAL_SEC, onNumber(value, fallback)))

const onRate = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) ? fallback : Math.min(2, Math.max(0.5, value))

const onVolume = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) ? fallback : Math.min(100, Math.max(0, Math.round(value)))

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

const speechSample = computed<string>(() => buildAlgoSpeechSample(settings.value.voice_template))

const previewVoice = (): void => {
  cancel()
  speak({
    parts: buildAlgoSpeechSampleParts(settings.value.voice_template),
    voiceUri: settings.value.voice_uri,
    rate: settings.value.voice_rate,
    volume: settings.value.voice_volume / 100,
  })
}
</script>

<template>
  <UiTermModal
    :open="open"
    title="Настройки алгоритмов"
    width="640px"
    @close="emit('close')"
  >
    <div class="scalping-settings">
      <p class="scalping-settings__intro">
        Только для блока «Алгоритмы» в разделе «Скальпинг». Покупаш / Продаваш — серии сделок одного объёма в одном ритме: ровный — сделка на каждом такте, рваный — на общей сетке шага, но с пропусками тактов.
      </p>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Биржи</h4>
        <ScalpingExchangeSelect
          v-model="settings.exchanges"
          :exchanges="ALGO_EXCHANGES"
        />
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Монеты</h4>
        <div class="scalping-settings__rows">
          <ScalpingAssetFilterRows
            v-model:only-assets="settings.only_assets"
            v-model:ignored-assets="settings.ignored_assets"
            only-hint="Серии только по выбранным монетам. Пусто — все монеты."
            ignored-hint="Серии этих монет не попадут в блок и очередь графиков."
          />
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Условия уведомлений</h4>
        <div class="scalping-settings__timeframes">
          <div
            class="scalping-settings__card"
            :class="{ 'scalping-settings__card_enabled': settings.pattern_p_enabled }"
          >
            <UiTermSwitch
              :model-value="settings.pattern_p_enabled"
              label="Покупаш / Продаваш · ровный"
              @update:model-value="settings.pattern_p_enabled = $event"
            />
            <p class="scalping-settings__hint">
              Сделки одного объёма на каждом такте: 5 с, 5 с, 5 с. Допускается до двух пропусков подряд после обнаружения.
            </p>
          </div>
          <div
            class="scalping-settings__card"
            :class="{ 'scalping-settings__card_enabled': settings.pattern_g_enabled }"
          >
            <UiTermSwitch
              :model-value="settings.pattern_g_enabled"
              label="Покупаш / Продаваш · рваный"
              @update:model-value="settings.pattern_g_enabled = $event"
            />
            <p class="scalping-settings__hint">
              Сделки одного объёма на общей сетке шага, но с пропусками: 1 с, 3 с, 1 с, 5 с. Бот стреляет по условию, а не на каждом такте.
            </p>
          </div>
          <div class="scalping-settings__card">
            <UiTermSwitch
              :model-value="settings.pattern_s_enabled"
              label="Подставляш"
              disabled
              @update:model-value="settings.pattern_s_enabled = $event"
            />
            <p class="scalping-settings__hint">
              Повторяющаяся лимитная заявка одного размера внутри спреда. В разработке.
            </p>
          </div>
        </div>
        <div class="scalping-settings__card">
          <p class="scalping-settings__hint">Фильтры общие для ровного и рваного ритма.</p>
          <div class="scalping-settings__grid">
            <label class="scalping-settings__field">
              <span>Объём сделки фьюч от, $</span>
              <UiTermNumberInput
                :model-value="settings.min_notional_usd_futures"
                :min="MIN_PRINT_NOTIONAL_USD"
                :step="1000"
                :disabled="!rhythmEnabled"
                align="left"
                @update:model-value="settings.min_notional_usd_futures = Math.max(MIN_PRINT_NOTIONAL_USD, onNumber($event, settings.min_notional_usd_futures))"
              />
            </label>
            <label class="scalping-settings__field">
              <span>Объём сделки спот от, $</span>
              <UiTermNumberInput
                :model-value="settings.min_notional_usd_spot"
                :min="MIN_PRINT_NOTIONAL_USD"
                :step="500"
                :disabled="!rhythmEnabled"
                align="left"
                @update:model-value="settings.min_notional_usd_spot = Math.max(MIN_PRINT_NOTIONAL_USD, onNumber($event, settings.min_notional_usd_spot))"
              />
            </label>
          </div>
          <p class="scalping-settings__hint">Минимум {{ MIN_PRINT_NOTIONAL_USD }} $ — ниже детектор не видит.</p>
          <label class="scalping-settings__field">
            <span>Сделок в серии от (мин. {{ MIN_SERIES_PRINTS }})</span>
            <UiTermNumberInput
              :model-value="settings.min_prints"
              :min="MIN_SERIES_PRINTS"
              :step="1"
              :disabled="!rhythmEnabled"
              align="left"
              @update:model-value="settings.min_prints = Math.max(MIN_SERIES_PRINTS, onInteger($event, settings.min_prints))"
            />
          </label>
          <div class="scalping-settings__grid">
            <label class="scalping-settings__field">
              <span>Шаг от, с</span>
              <UiTermNumberInput
                :model-value="settings.min_interval_sec"
                :min="MIN_SERIES_INTERVAL_SEC"
                :max="MAX_SERIES_INTERVAL_SEC"
                :step="0.5"
                :disabled="!rhythmEnabled"
                align="left"
                @update:model-value="settings.min_interval_sec = onInterval($event, settings.min_interval_sec)"
              />
            </label>
            <label class="scalping-settings__field">
              <span>Шаг до, с</span>
              <UiTermNumberInput
                :model-value="settings.max_interval_sec"
                :min="MIN_SERIES_INTERVAL_SEC"
                :max="MAX_SERIES_INTERVAL_SEC"
                :step="0.5"
                :disabled="!rhythmEnabled"
                align="left"
                @update:model-value="settings.max_interval_sec = onInterval($event, settings.max_interval_sec)"
              />
            </label>
          </div>
          <div class="scalping-settings__field">
            <span>Направление</span>
            <UiTermSelect
              :model-value="settings.sides"
              :options="SIDE_OPTIONS"
              :disabled="!rhythmEnabled"
              @update:model-value="onSideChange"
            />
          </div>
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Звук и озвучка</h4>
        <UiTermSwitch
          :model-value="settings.sound_enabled"
          label="Звук новых серий"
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
            Плейсхолдеры: {algo}, {coin}, {volume}, {side}, {interval}, {prints}, {exchange}
          </p>
        </template>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Автооткрытие в терминале</h4>
        <p class="scalping-settings__hint">
          Монета открывается в выбранном терминале, когда в блок приходит новая серия, прошедшая отбор.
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
              @update:model-value="settings.open_cooldown_sec = onInteger($event, settings.open_cooldown_sec)"
            />
          </label>
        </div>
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
