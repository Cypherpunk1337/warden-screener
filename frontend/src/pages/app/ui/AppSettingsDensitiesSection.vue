<script setup lang="ts">
import type { TgChartInterval, TgChartPreference } from '@/shared/api/types'
import AppSettingsTgChartInterval from './AppSettingsTgChartInterval.vue'
import { computed, ref } from 'vue'
import { UiTermButton, UiTermColorInput, UiTermMultiSelect, UiTermNumberInput, UiTermSelect, UiTermSwitch } from '@/shared/ui/terminal'
import type { DensitySizeClass } from '@/shared/api/types'
import type { DensityNotificationSettings } from '@/shared/composables/useDensityNotificationSettings'
import type { NotificationSoundSettings, NotificationSoundType } from '@/shared/composables'
import SoundPicker from './SoundPicker.vue'
import { DENSITY_EXCHANGE_OPTIONS } from '../model/density/exchanges'
import {
  createDefaultSettings,
  DEFAULT_DENSITY_MIN_SIZE,
  DENSITY_CLASS_LABELS,
  DENSITY_DISTANCE_OPTIONS,
  DENSITY_LIFETIME_OPTIONS,
  DENSITY_SIZE_CLASSES,
  type DensitySettings,
} from '../model/density/settings'

const props = defineProps<{
  settings: DensitySettings
  resetTo?: DensitySettings
  notificationSettings?: DensityNotificationSettings
  tgEnabled?: boolean
  tgChart?: TgChartPreference
  soundSettings?: NotificationSoundSettings
}>()

const emit = defineEmits<{
  'update:settings': [settings: DensitySettings]
  notificationToggle: [tier: keyof DensityNotificationSettings, value: boolean]
  tgEnabledChange: [value: boolean]
  tgChartChange: [value: TgChartPreference]
  soundSelect: [type: NotificationSoundType, soundId: string]
}>()

const onTgChartEnabledChange = (enabled: boolean): void => {
  if (props.tgChart) emit('tgChartChange', { ...props.tgChart, enabled })
}

const onTgChartIntervalChange = (interval: TgChartInterval): void => {
  if (props.tgChart) emit('tgChartChange', { ...props.tgChart, interval })
}

const NOTIFICATION_TIERS: { key: keyof DensityNotificationSettings; label: string }[] = [
  { key: 'base_tier', label: 'Малые плотности' },
  { key: 'tier_1', label: 'Средние плотности' },
  { key: 'tier_2', label: 'Крупные плотности' },
]

const NOTIFICATION_SOUNDS: { type: NotificationSoundType; label: string }[] = [
  { type: 'density_appeared', label: 'Звук — Новая' },
  { type: 'density_approach', label: 'Звук — Подход' },
  { type: 'density_erosion', label: 'Звук — Разъедание' },
]

const draft = ref<DensitySettings>(JSON.parse(JSON.stringify(props.settings)))

const save = (): void => {
  emit('update:settings', JSON.parse(JSON.stringify(draft.value)))
}

const isDirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.settings))

defineExpose({ save, isDirty })

const CLASS_HINTS: Record<DensitySizeClass, string> = {
  small: 'Заявка, которая заметно выделяется на фоне обычных в стакане',
  medium: 'Заметно крупнее малой',
  large: 'Самые сильные стены в стакане',
}

const setClassVisible = (sizeClass: DensitySizeClass, visible: boolean): void => {
  draft.value.visibleClasses[sizeClass] = visible
}

const setClassColor = (sizeClass: DensitySizeClass, color: string): void => {
  draft.value.classColors[sizeClass] = color
}

const lifetimeOptions = DENSITY_LIFETIME_OPTIONS.map((option) => ({
  value: String(option.value),
  label: option.label,
}))

const selectLifetime = (value: string): void => {
  draft.value.minLifetimeSec = Number(value)
}

const distanceOptions = DENSITY_DISTANCE_OPTIONS.map((value) => ({
  value: String(value),
  label: `${value}%`,
}))

const selectDistance = (value: string): void => {
  draft.value.distanceLimitPercent = Number(value)
}

const setMinSize = (value: number | null): void => {
  draft.value.minSize = value !== null && value > 0 ? value : DEFAULT_DENSITY_MIN_SIZE
}

const DENSITIES_PER_SIDE_OPTIONS = [0, 1, 2, 3, 4, 5] as const

const perSideOptions = DENSITIES_PER_SIDE_OPTIONS.map((value) => ({
  value: String(value),
  label: value === 0 ? 'Все' : String(value),
}))

const selectPerSide = (value: string): void => {
  draft.value.densitiesPerSide = Number(value)
}

const unhideAsset = (baseAsset: string): void => {
  draft.value.hiddenAssets = draft.value.hiddenAssets.filter((asset) => asset !== baseAsset)
}

const handleReset = (): void => {
  draft.value = props.resetTo
    ? JSON.parse(JSON.stringify(props.resetTo))
    : createDefaultSettings()
}
</script>


<template>
  <div class="density-settings-section">
    <section class="density-settings__block">
      <h3 class="density-settings__title">Биржи</h3>
      <UiTermMultiSelect
        v-model="draft.selectedExchanges"
        :options="DENSITY_EXCHANGE_OPTIONS"
        placeholder="Биржи не выбраны"
        data-testid="density-exchanges"
      />
    </section>

    <section class="density-settings__block">
      <h3 class="density-settings__title">Какие плотности показывать</h3>
      <div class="density-settings__class-grid">
        <div
          v-for="sizeClass in DENSITY_SIZE_CLASSES"
          :key="sizeClass"
          class="density-settings__class-card"
          :class="{ 'density-settings__class-card_off': !draft.visibleClasses[sizeClass] }"
          :style="{ '--density-class-color': draft.classColors[sizeClass] }"
          :data-testid="`density-class-${sizeClass}`"
        >
          <div class="density-settings__class-head">
            <UiTermColorInput
              class="density-settings__class-color"
              :model-value="draft.classColors[sizeClass]"
              @update:model-value="setClassColor(sizeClass, $event)"
            />
            <UiTermSwitch
              class="density-settings__class-switch"
              :model-value="draft.visibleClasses[sizeClass]"
              :label="DENSITY_CLASS_LABELS[sizeClass]"
              variant="inline"
              @update:model-value="setClassVisible(sizeClass, $event)"
            />
          </div>
          <p class="density-settings__class-hint">{{ CLASS_HINTS[sizeClass] }}</p>
        </div>
      </div>
    </section>

    <section class="density-settings__block">
      <h3 class="density-settings__title">Фильтры</h3>
      <div class="density-settings__rows">
        <div class="density-settings__row">
          <div class="density-settings__row-text">
            <span class="density-settings__row-label">Минимальный размер, $</span>
            <span class="density-settings__row-hint">Плотности меньше этой суммы не показываются и не приходят в уведомления и Telegram</span>
          </div>
          <UiTermNumberInput
            :model-value="draft.minSize"
            :min="DEFAULT_DENSITY_MIN_SIZE"
            :step="10000"
            width="120px"
            data-testid="density-min-size"
            @update:model-value="setMinSize"
          />
        </div>
        <div class="density-settings__row">
          <div class="density-settings__row-text">
            <span class="density-settings__row-label">Время жизни</span>
            <span class="density-settings__row-hint">Показывать плотности, которые стоят не меньше этого времени</span>
          </div>
          <UiTermSelect
            :model-value="String(draft.minLifetimeSec)"
            :options="lifetimeOptions"
            width="120px"
            data-testid="density-lifetime"
            @update:model-value="selectLifetime"
          />
        </div>
        <div class="density-settings__row">
          <div class="density-settings__row-text">
            <span class="density-settings__row-label">Расстояние до плотности</span>
            <span class="density-settings__row-hint">Показывать плотности не дальше этого расстояния от цены</span>
          </div>
          <UiTermSelect
            :model-value="String(draft.distanceLimitPercent)"
            :options="distanceOptions"
            width="120px"
            data-testid="density-distance"
            @update:model-value="selectDistance"
          />
        </div>
        <div class="density-settings__row">
          <div class="density-settings__row-text">
            <span class="density-settings__row-label">Количество плотностей</span>
            <span class="density-settings__row-hint">Сколько плотностей показывать на каждую сторону стакана</span>
          </div>
          <UiTermSelect
            :model-value="String(draft.densitiesPerSide)"
            :options="perSideOptions"
            width="120px"
            @update:model-value="selectPerSide"
          />
        </div>
      </div>
    </section>

    <section
      v-if="props.notificationSettings && props.soundSettings"
      class="density-settings__block"
    >
      <h3 class="density-settings__title">Уведомления</h3>
      <div class="density-settings__rows">
        <div
          v-for="tier in NOTIFICATION_TIERS"
          :key="tier.key"
          class="density-settings__row"
        >
          <UiTermSwitch
            class="density-settings__row-switch"
            :model-value="props.notificationSettings[tier.key]"
            :label="tier.label"
            @update:model-value="emit('notificationToggle', tier.key, $event)"
          />
        </div>
        <div
          v-for="sound in NOTIFICATION_SOUNDS"
          :key="sound.type"
          class="density-settings__row"
        >
          <span class="density-settings__row-label">{{ sound.label }}</span>
          <SoundPicker
            :model-value="props.soundSettings.sounds[sound.type]"
            :preview-volume="props.soundSettings.volume"
            @update:model-value="emit('soundSelect', sound.type, $event)"
          />
        </div>
        <div class="density-settings__row">
          <UiTermSwitch
            class="density-settings__row-switch"
            :model-value="props.tgEnabled ?? false"
            label="Получать уведомления в Telegram"
            @update:model-value="emit('tgEnabledChange', $event)"
          />
        </div>
        <template v-if="props.tgChart && props.tgEnabled">
          <div class="density-settings__row">
            <UiTermSwitch
              class="density-settings__row-switch"
              data-testid="tg-chart-density-enabled"
              :model-value="props.tgChart.enabled"
              label="Показывать график в сообщении бота"
              @update:model-value="onTgChartEnabledChange"
            />
          </div>
          <div
            v-if="props.tgChart.enabled"
            class="density-settings__row"
          >
            <span class="density-settings__row-label">Таймфрейм графика</span>
            <AppSettingsTgChartInterval
              :model-value="props.tgChart.interval"
              test-id="tg-chart-density-interval"
              @update:model-value="onTgChartIntervalChange"
            />
          </div>
        </template>
      </div>
    </section>

    <section class="density-settings__block">
      <h3 class="density-settings__title">Скрытые монеты</h3>
      <div
        v-if="draft.hiddenAssets.length > 0"
        class="density-settings__hidden"
        data-testid="density-hidden-assets"
      >
        <UiTermButton
          v-for="asset in draft.hiddenAssets"
          :key="asset"
          size="sm"
          :title="`Показать ${asset} снова`"
          @click="unhideAsset(asset)"
        >
          {{ asset }} ×
        </UiTermButton>
      </div>
      <p
        v-else
        class="density-settings__muted"
      >
        Монеты скрываются кнопкой с глазом на карточке плотностей.
      </p>
    </section>

    <div class="density-settings__footer">
      <UiTermButton
        size="sm"
        @click="handleReset"
      >
        Сбросить настройки
      </UiTermButton>
    </div>
  </div>
</template>

<style lang="scss">
.density-settings-section {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-4);
}

.density-settings__block {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
}

.density-settings__title {
  margin: 0;
  font-size: 0.82rem;
  font-weight: 600;
  color: var(--app-text);
}









.density-settings__class-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--app-space-2);
}

.density-settings__class-card {
  display: flex;
  flex-direction: column;
  gap: var(--app-space-2);
  padding: var(--app-space-3);
  border: 1px solid var(--app-border);
  border-left: 3px solid var(--density-class-color);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-soft);
  transition: opacity 0.12s ease;
}

.density-settings__class-card_off {
  opacity: 0.55;
}

.density-settings__class-head {
  display: flex;
  align-items: center;
  gap: var(--app-space-2);
}

.density-settings__class-color {
  --ui-term-color-input-width: 22px;
  --ui-term-color-input-height: 22px;
  flex-shrink: 0;
}

.density-settings__class-switch {
  flex: 1;
  min-width: 0;
}

.density-settings__class-hint {
  margin: 0;
  font-size: 0.72rem;
  line-height: 1.35;
  color: var(--app-muted);
}

.density-settings__rows {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-soft);
}

.density-settings__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--app-space-4);
  padding: var(--app-space-2) var(--app-space-3);

  & + & {
    border-top: 1px solid var(--app-border);
  }
}

.density-settings__row-switch {
  flex: 1;
  min-width: 0;
}

.density-settings__row-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.density-settings__row-label {
  font-size: 0.78rem;
  font-weight: 500;
  color: var(--app-text);
}

.density-settings__row-hint {
  font-size: 0.72rem;
  color: var(--app-muted);
}

.density-settings__hidden {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.density-settings__muted {
  margin: 0;
  font-size: 0.74rem;
  color: var(--app-muted);
}

.density-settings__footer {
  display: flex;
  justify-content: flex-end;
  padding-top: var(--app-space-3);
  border-top: 1px solid var(--app-border);
}

.app-page_mobile .density-settings__class-grid {
  grid-template-columns: minmax(0, 1fr);
}
</style>
