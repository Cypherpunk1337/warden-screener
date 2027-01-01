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
import SymbolListPicker from '@/shared/ui/symbol-list-picker/ui/SymbolListPicker.vue'
import LinkGroupPicker from './LinkGroupPicker.vue'
import SoundPicker from './SoundPicker.vue'
import { useSpeech, voiceId } from '@/shared/composables'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { buildTwapSpeechSample, buildTwapSpeechSampleParts } from '../model/scalping/twapSpeech'
import { useScalpingTwapSettings } from '../model/scalping/useScalpingTwapSettings'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const { createDraft, commitDraft, resetDraft } = useScalpingTwapSettings()
const settings = ref(createDraft())

watch(() => props.open, (open) => {
  if (open) settings.value = createDraft()
}, { immediate: true })

const save = (): void => {
  commitDraft(settings.value)
  emit('close')
}

const { searchIndex } = useSymbolsData()

const SORT_OPTIONS: UiTermSelectOption[] = [
  { value: 'recent', label: 'Сначала новые' },
  { value: 'volume', label: 'Сначала крупные' },
]

const onSortChange = (value: string): void => {
  settings.value.sort = value === 'volume' ? 'volume' : 'recent'
}

const onNumber = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : value

const onMinutes = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : Math.floor(value)

const onCooldown = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : Math.floor(value)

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

const speechSample = computed<string>(() => buildTwapSpeechSample(settings.value.voice_template))

const previewVoice = (): void => {
  cancel()
  speak({
    parts: buildTwapSpeechSampleParts(settings.value.voice_template),
    voiceUri: settings.value.voice_uri,
    rate: settings.value.voice_rate,
    volume: settings.value.voice_volume / 100,
  })
}
</script>

<template>
  <UiTermModal
    :open="open"
    title="Настройки TWAP"
    width="640px"
    @close="emit('close')"
  >
    <div class="scalping-settings">
      <p class="scalping-settings__intro">
        Только для блока «TWAP» в разделе «Скальпинг». Источник — исполняющиеся TWAP-ордера Hyperliquid.
      </p>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Отбор ордеров</h4>
        <div class="scalping-settings__grid">
          <label class="scalping-settings__field">
            <span>Объём от, $</span>
            <UiTermNumberInput
              :model-value="settings.min_notional_usd"
              :min="0"
              :step="50000"
              align="left"
              @update:model-value="settings.min_notional_usd = onNumber($event, settings.min_notional_usd)"
            />
          </label>
          <div class="scalping-settings__field">
            <span>Сортировка</span>
            <UiTermSelect
              :model-value="settings.sort"
              :options="SORT_OPTIONS"
              @update:model-value="onSortChange"
            />
          </div>
        </div>
        <div class="scalping-settings__grid">
          <label class="scalping-settings__field">
            <span>Длительность до, мин</span>
            <UiTermNumberInput
              :model-value="settings.max_minutes"
              :min="0"
              :step="5"
              align="left"
              @update:model-value="settings.max_minutes = onMinutes($event, settings.max_minutes)"
            />
          </label>
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Звук и озвучка</h4>
        <UiTermSwitch
          :model-value="settings.sound_enabled"
          label="Звук новых TWAP"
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
            Плейсхолдеры: {coin}, {side}, {volume}, {duration}, {progress}
          </p>
        </template>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Автооткрытие в терминале</h4>
        <p class="scalping-settings__hint">
          Монета открывается в выбранном терминале, когда в блок приходит новый TWAP, прошедший отбор.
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
      <section class="scalping-settings__blacklist">
        <SymbolListPicker
          :model-value="settings.ignored_assets"
          :search-index="searchIndex"
          title="Чёрный список монет"
          placeholder="Найти монету…"
          remove-aria-prefix="Убрать из чёрного списка:"
          match-mode="base_asset"
          @update:model-value="settings.ignored_assets = $event"
        />
        <p class="scalping-settings__hint">
          TWAP этих монет не попадут в блок и очередь графиков.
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
