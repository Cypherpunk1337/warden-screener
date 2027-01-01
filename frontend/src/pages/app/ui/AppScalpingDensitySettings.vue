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
import SoundPicker from './SoundPicker.vue'
import { useSpeech, voiceId } from '@/shared/composables'
import { DENSITY_CLASS_LABELS, DENSITY_LIFETIME_OPTIONS, DENSITY_SIZE_CLASSES } from '../model/density/settings'
import { DENSITY_MODE_LABELS } from '../model/density/view'
import { buildDensitySpeechSample, buildDensitySpeechSampleParts } from '../model/scalping/densitySpeech'
import {
  SCALPING_DENSITY_DISTANCE_OPTIONS,
  SCALPING_DENSITY_EXCHANGES,
  SCALPING_DENSITY_RULE_KEYS,
  useScalpingDensitySettings,
  type ScalpingDensityRuleKey,
} from '../model/scalping/useScalpingDensitySettings'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const { createDraft, commitDraft, resetDraft } = useScalpingDensitySettings()
const settings = ref(createDraft())

watch(() => props.open, (open) => {
  if (open) settings.value = createDraft()
}, { immediate: true })

const save = (): void => {
  commitDraft(settings.value)
  emit('close')
}

const RULES: Record<ScalpingDensityRuleKey, { title: string; hint: string; hasDistance: boolean }> = {
  appeared: {
    title: 'Новая плотность',
    hint: 'Плотность простояла заданное время и находится не дальше заданного расстояния от цены.',
    hasDistance: true,
  },
  cluster: {
    title: 'Новый завал',
    hint: 'Несколько крупных заявок рядом, которые вместе дают плотность.',
    hasDistance: true,
  },
  approach: {
    title: 'Подход к плотности/завалу',
    hint: 'Цена подошла вплотную к плотности или завалу.',
    hasDistance: false,
  },
  erosion: {
    title: 'Разъедание',
    hint: 'Рыночные сделки съели половину плотности.',
    hasDistance: false,
  },
}

const lifetimeOptions: UiTermSelectOption[] = DENSITY_LIFETIME_OPTIONS.map((option) => ({
  value: String(option.value),
  label: option.label,
}))

const distanceOptions: UiTermSelectOption[] = SCALPING_DENSITY_DISTANCE_OPTIONS.map((value) => ({
  value: String(value),
  label: `${value}%`,
}))

const onMinVolume = (value: number | null, fallback: number): number =>
  value === null || !Number.isFinite(value) || value < 0 ? fallback : value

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

const speechSample = computed<string>(() => buildDensitySpeechSample(settings.value.voice_template))

const previewVoice = (): void => {
  cancel()
  speak({
    parts: buildDensitySpeechSampleParts(settings.value.voice_template),
    voiceUri: settings.value.voice_uri,
    rate: settings.value.voice_rate,
    volume: settings.value.voice_volume / 100,
  })
}
</script>

<template>
  <UiTermModal
    :open="open"
    title="Настройки плотностей"
    width="720px"
    @close="emit('close')"
  >
    <div class="scalping-settings">
      <p class="scalping-settings__intro">
        Только для блока «Плотности» в разделе «Скальпинг». Раздел работает только с режимом плотностей «{{ DENSITY_MODE_LABELS.v2 }}» — независимо от режима, выбранного в настройках плотностей. Для каждого события выберите классы, время жизни плотности и расстояние до цены.
      </p>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Биржи</h4>
        <ScalpingExchangeSelect
          v-model="settings.exchanges"
          :exchanges="SCALPING_DENSITY_EXCHANGES"
        />
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">События</h4>
        <div class="scalping-settings__grid">
          <div
            v-for="ruleKey in SCALPING_DENSITY_RULE_KEYS"
            :key="ruleKey"
            class="scalping-settings__card"
            :class="{ 'scalping-settings__card_enabled': settings.rules[ruleKey].enabled }"
            :data-testid="`scalping-density-rule-${ruleKey}`"
          >
            <UiTermSwitch
              :model-value="settings.rules[ruleKey].enabled"
              :label="RULES[ruleKey].title"
              @update:model-value="settings.rules[ruleKey].enabled = $event"
            />
            <p class="scalping-settings__hint">{{ RULES[ruleKey].hint }}</p>
            <div class="scalping-settings__field">
              <span>Классы</span>
              <div class="scalping-settings__auto-open">
                <UiTermSwitch
                  v-for="sizeClass in DENSITY_SIZE_CLASSES"
                  :key="sizeClass"
                  :model-value="settings.rules[ruleKey].classes[sizeClass]"
                  :label="DENSITY_CLASS_LABELS[sizeClass]"
                  :disabled="!settings.rules[ruleKey].enabled"
                  variant="inline"
                  @update:model-value="settings.rules[ruleKey].classes[sizeClass] = $event"
                />
              </div>
            </div>
            <div class="scalping-settings__grid">
              <div class="scalping-settings__field">
                <span>Живёт не меньше</span>
                <UiTermSelect
                  :model-value="String(settings.rules[ruleKey].min_lifetime_sec)"
                  :options="lifetimeOptions"
                  :disabled="!settings.rules[ruleKey].enabled"
                  @update:model-value="settings.rules[ruleKey].min_lifetime_sec = Number($event)"
                />
              </div>
              <div
                v-if="RULES[ruleKey].hasDistance"
                class="scalping-settings__field"
              >
                <span>До цены не дальше</span>
                <UiTermSelect
                  :model-value="String(settings.rules[ruleKey].max_distance_percent)"
                  :options="distanceOptions"
                  :disabled="!settings.rules[ruleKey].enabled"
                  @update:model-value="settings.rules[ruleKey].max_distance_percent = Number($event)"
                />
              </div>
            </div>
          </div>
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Фильтры</h4>
        <div class="scalping-settings__rows">
          <div class="scalping-settings__row">
            <div class="scalping-settings__row-text">
              <span class="scalping-settings__row-label">Плотность от, $</span>
              <span class="scalping-settings__row-hint">Работает поверх классов: меньшие плотности не попадут в блок, даже если их класс включён. 0 — без ограничения.</span>
            </div>
            <UiTermNumberInput
              :model-value="settings.min_volume_usd"
              :min="0"
              :step="50000"
              width="140px"
              align="left"
              data-testid="scalping-density-min-volume"
              @update:model-value="settings.min_volume_usd = onMinVolume($event, settings.min_volume_usd)"
            />
          </div>
          <ScalpingAssetFilterRows
            v-model:only-assets="settings.only_assets"
            v-model:ignored-assets="settings.ignored_assets"
            only-hint="Плотности только по выбранным монетам. Пусто — все монеты."
            ignored-hint="События по этим монетам не попадут в блок и очередь графиков."
          />
        </div>
      </section>
      <section class="scalping-settings__section">
        <h4 class="scalping-settings__title">Звук и озвучка</h4>
        <UiTermSwitch
          :model-value="settings.sound_enabled"
          label="Звук новых событий"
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
            Плейсхолдеры: {event}, {class}, {coin}, {side}, {volume}, {distance}, {exchange}
          </p>
        </template>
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
          <UiTermButton
            tone="primary"
            @click="save"
          >
            Сохранить
          </UiTermButton>
        </div>
      </div>
    </template>
  </UiTermModal>
</template>
