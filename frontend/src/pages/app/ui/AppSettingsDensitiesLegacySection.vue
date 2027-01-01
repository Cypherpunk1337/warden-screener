<script setup lang="ts">
import type { TgChartInterval, TgChartPreference } from '@/shared/api/types'
import AppSettingsTgChartInterval from './AppSettingsTgChartInterval.vue'
import { computed, ref } from 'vue'
import type { BaseAssetInfo } from '@/shared/api/types'
import type { DensityNotificationSettings } from '@/shared/composables/useDensityNotificationSettings'
import type { NotificationSoundSettings, NotificationSoundType } from '@/shared/composables'
import IconEye from '@/shared/ui/icon-eye/ui/IconEye.vue'
import { UiTermCoinSelect, UiTermColorInput, UiTermMultiSelect, UiTermSelect, UiTermSwitch } from '@/shared/ui/terminal'
import SoundPicker from './SoundPicker.vue'
import { DENSITY_EXCHANGE_OPTIONS, DENSITY_EXCHANGES } from '../model/density/exchanges'
import {
  createDefaultLegacySettings,
  DEFAULT_MIN_SIZE,
  densityVolMax,
  type LegacyDensitySettings,
  type SymbolOverride,
} from '../model/density/legacySettings'
import { DENSITY_DISTANCE_OPTIONS, DENSITY_LIFETIME_OPTIONS } from '../model/density/settings'

const VOL_STEP = 100_000

const props = defineProps<{
  settings: LegacyDensitySettings
  baseAssets: BaseAssetInfo[]
  serverBaseSizes: Map<string, number>
  serverDefaultBaseSize: number
  resetTo?: LegacyDensitySettings
  notificationSettings?: DensityNotificationSettings
  tgEnabled?: boolean
  tgChart?: TgChartPreference
  soundSettings?: NotificationSoundSettings
}>()

const emit = defineEmits<{
  'update:settings': [settings: LegacyDensitySettings]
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
  { key: 'base_tier', label: 'Базовые плотности' },
  { key: 'tier_1', label: 'Средние плотности' },
  { key: 'tier_2', label: 'Большие плотности' },
]

const NOTIFICATION_SOUNDS: { type: NotificationSoundType; label: string }[] = [
  { type: 'density_appeared', label: 'Звук — Новая' },
  { type: 'density_approach', label: 'Звук — Подход' },
  { type: 'density_erosion', label: 'Звук — Разъедание' },
]

const draft = ref<LegacyDensitySettings>(JSON.parse(JSON.stringify(props.settings)))

const save = (): void => {
  emit('update:settings', JSON.parse(JSON.stringify(draft.value)))
}

const isDirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.settings))

defineExpose({ save, isDirty })

const getMinSize = (key: string): number => draft.value.minSizes[key] ?? DEFAULT_MIN_SIZE

const setMinSize = (key: string, value: number): void => {
  draft.value.minSizes[key] = value
}

const volMin = computed(() => Math.max(VOL_STEP, Math.ceil(props.serverDefaultBaseSize / VOL_STEP) * VOL_STEP))
const volMax = computed(() => densityVolMax(volMin.value, false))

const volProgress = (value: number): number => ((value - volMin.value) / (volMax.value - volMin.value)) * 100

const overrideVolMin = (baseAsset: string): number => {
  const server = props.serverBaseSizes.get(baseAsset) ?? props.serverDefaultBaseSize
  return Math.max(VOL_STEP, Math.ceil(server / VOL_STEP) * VOL_STEP)
}

const overrideVolMax = (baseAsset: string): number => densityVolMax(overrideVolMin(baseAsset), props.serverBaseSizes.has(baseAsset))

const overrideVolProgress = (baseAsset: string, value: number): number => {
  const min = overrideVolMin(baseAsset)
  const max = overrideVolMax(baseAsset)
  if (max <= min) return 0
  return ((value - min) / (max - min)) * 100
}

const formatVol = (value: number): string => {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, '')}M$`
  return `${Math.round(value / 1_000)}K$`
}

const setTierMultiplier = (index: number, value: string): void => {
  const num = Number(value)
  if (Number.isFinite(num) && draft.value.tiers[index as 0 | 1]) {
    const clamped = Math.max(1, Math.round(num))
    draft.value.tiers[index as 0 | 1].multiplier = clamped
  }
}

const setTierColor = (index: number, value: string): void => {
  if (draft.value.tiers[index as 0 | 1]) {
    draft.value.tiers[index as 0 | 1].color = value
  }
}

const toggleTierVisibility = (index: number): void => {
  if (draft.value.tiers[index as 0 | 1]) {
    draft.value.tiers[index as 0 | 1].visible = !draft.value.tiers[index as 0 | 1].visible
  }
}

const DENSITIES_PER_SIDE_OPTIONS = [0, 1, 2, 3, 4, 5] as const

const perSideLabel = (value: number): string => value === 0 ? 'Все' : String(value)

const perSideOptions = DENSITIES_PER_SIDE_OPTIONS.map((value) => ({
  value: String(value),
  label: perSideLabel(value),
}))

const selectPerSide = (value: string): void => {
  draft.value.densitiesPerSide = Number(value)
}

const lifetimeOptions = [
  { value: '0', label: 'Сразу' },
  ...DENSITY_LIFETIME_OPTIONS.map((option) => ({ value: String(option.value), label: option.label })),
]

const selectLifetime = (value: string): void => {
  draft.value.minLifetimeSec = Number(value)
}

const distanceOptions = DENSITY_DISTANCE_OPTIONS.map((value) => ({ value: String(value), label: `${value}%` }))

const selectDistance = (value: string): void => {
  draft.value.distanceLimitPercent = Number(value)
}

const selectedNewBaseAsset = ref('')

const availableBaseAssets = computed(() => {
  const existing = new Set(draft.value.symbolOverrides.map((o: SymbolOverride) => o.baseAsset))
  return props.baseAssets.filter((ba) => !existing.has(ba.base_asset))
})

const searchBaseAssets = (query: string): string[] => {
  const search = query.toUpperCase().trim()
  if (!search) return []
  const matched = availableBaseAssets.value
    .filter((ba) => ba.base_asset.toUpperCase().includes(search))
    .map((ba) => ba.base_asset)
  matched.sort((a, b) => {
    const au = a.toUpperCase()
    const bu = b.toUpperCase()
    if (au === search && bu !== search) return -1
    if (bu === search && au !== search) return 1
    const aStarts = au.startsWith(search)
    const bStarts = bu.startsWith(search)
    if (aStarts && !bStarts) return -1
    if (bStarts && !aStarts) return 1
    return au.localeCompare(bu)
  })
  return matched.slice(0, 20)
}

const addOverride = (): void => {
  if (!selectedNewBaseAsset.value) return
  const seed = props.serverBaseSizes.get(selectedNewBaseAsset.value) ?? (props.serverDefaultBaseSize || DEFAULT_MIN_SIZE)
  draft.value.symbolOverrides.push({
    baseAsset: selectedNewBaseAsset.value,
    minSizeSpot: seed,
    minSizeFutures: seed,
    visible: true,
    exchanges: [...draft.value.selectedExchanges],
    tier1Multiplier: null,
    tier2Multiplier: null,
  })
  selectedNewBaseAsset.value = ''
}

const removeOverride = (index: number): void => {
  draft.value.symbolOverrides.splice(index, 1)
}

const setOverrideMinSize = (index: number, market: 'spot' | 'futures', value: string): void => {
  const override = draft.value.symbolOverrides[index]
  if (!override) return
  const num = Number(value)
  if (Number.isFinite(num) && num > 0) {
    if (market === 'spot') override.minSizeSpot = num
    else override.minSizeFutures = num
  }
}

const setOverrideTierMultiplier = (index: number, tier: 1 | 2, value: string): void => {
  const override = draft.value.symbolOverrides[index]
  if (!override) return
  const trimmed = value.trim()
  if (trimmed === '') {
    if (tier === 1) override.tier1Multiplier = null
    else override.tier2Multiplier = null
    return
  }
  const num = Number(trimmed)
  if (!Number.isFinite(num) || num <= 0) return
  const clamped = Math.max(1, Math.round(num))
  if (tier === 1) override.tier1Multiplier = clamped
  else override.tier2Multiplier = clamped
}

const toggleOverrideVisibility = (index: number): void => {
  const override = draft.value.symbolOverrides[index]
  if (!override) return
  override.visible = !override.visible
}

const isOverrideExchangeChecked = (index: number, exchangeId: string, marketType: string): boolean =>
  draft.value.symbolOverrides[index]?.exchanges.includes(`${exchangeId}:${marketType}`) ?? false

const toggleOverrideExchange = (index: number, exchangeId: string, marketType: string): void => {
  const override = draft.value.symbolOverrides[index]
  if (!override) return
  const key = `${exchangeId}:${marketType}`
  const exchanges = override.exchanges
  const idx = exchanges.indexOf(key)
  if (idx >= 0) {
    exchanges.splice(idx, 1)
  } else {
    exchanges.push(key)
  }
}

const handleReset = (): void => {
  draft.value = props.resetTo
    ? JSON.parse(JSON.stringify(props.resetTo))
    : createDefaultLegacySettings()
}
</script>

<template>
  <div class="density-legacy-section">
    <section class="density-legacy-section__group">
      <h3 class="density-legacy-section__group-title">
        Биржи
      </h3>
      <UiTermMultiSelect
        v-model="draft.selectedExchanges"
        :options="DENSITY_EXCHANGE_OPTIONS"
        placeholder="Биржи не выбраны"
        data-testid="density-exchanges"
      />
    </section>

    <div class="density-legacy-section__body">
      <div class="density-legacy-section__left">
        <section class="density-legacy-section__group">
          <h3 class="density-legacy-section__group-title">
            Базовая плотность
          </h3>
          <div class="density-legacy__min-sizes">
            <div
              v-for="exchange in DENSITY_EXCHANGES"
              :key="exchange.id"
              class="density-legacy__min-size-row"
            >
              <div
                class="density-legacy__logo"
                :title="exchange.label"
              >
                <img
                  :src="exchange.logo"
                  :alt="exchange.label"
                  class="density-legacy__logo-img"
                >
              </div>
              <template
                v-for="market in exchange.markets"
                :key="market.type"
              >
                <span class="density-legacy__min-size-label">{{ market.label }}</span>
                <div class="density-legacy__vol-control">
                  <div
                    class="density-legacy__vol-bar"
                    :style="{ width: `${volProgress(getMinSize(`${exchange.id}:${market.type}`))}%` }"
                  />
                  <span class="density-legacy__vol-value">{{ formatVol(getMinSize(`${exchange.id}:${market.type}`)) }}</span>
                  <input
                    class="density-legacy__vol-range"
                    type="range"
                    :min="volMin"
                    :max="volMax"
                    :step="VOL_STEP"
                    :value="getMinSize(`${exchange.id}:${market.type}`)"
                    @input="setMinSize(`${exchange.id}:${market.type}`, Number(($event.target as HTMLInputElement).value))"
                  >
                </div>
              </template>
            </div>
          </div>
        </section>
      </div>

      <div class="density-legacy-section__right">
        <section class="density-legacy-section__group">
          <h3 class="density-legacy-section__group-title">
            Количество плотностей
          </h3>
          <div class="density-legacy__per-side">
            <UiTermSelect
              class="density-legacy__per-side-select"
              :model-value="String(draft.densitiesPerSide)"
              :options="perSideOptions"
              width="64px"
              @update:model-value="selectPerSide"
            />
            <span class="density-legacy__per-side-hint">на каждый side</span>
          </div>
        </section>

        <section class="density-legacy-section__group">
          <h3 class="density-legacy-section__group-title">
            Фильтры
          </h3>
          <div class="density-legacy__filters">
            <div class="density-legacy__per-side">
              <UiTermSelect
                :model-value="String(draft.minLifetimeSec)"
                :options="lifetimeOptions"
                width="96px"
                data-testid="density-legacy-lifetime"
                @update:model-value="selectLifetime"
              />
              <span class="density-legacy__per-side-hint">время жизни с момента появления</span>
            </div>
            <div class="density-legacy__per-side">
              <UiTermSelect
                :model-value="String(draft.distanceLimitPercent)"
                :options="distanceOptions"
                width="96px"
                data-testid="density-legacy-distance"
                @update:model-value="selectDistance"
              />
              <span class="density-legacy__per-side-hint">расстояние от цены</span>
            </div>
          </div>
        </section>

        <section class="density-legacy-section__group">
          <h3 class="density-legacy-section__group-title">
            Заполнение
          </h3>
          <div class="density-legacy__tiers">
            <div class="density-legacy__tier">
              <span class="density-legacy__tier-name">Базовая плотность</span>
              <UiTermColorInput
                class="density-legacy__tier-color"
                :model-value="draft.baseTier.color"
                @update:model-value="draft.baseTier.color = $event"
              />
              <button
                type="button"
                class="density-legacy__tier-toggle"
                :class="{ 'density-legacy__tier-toggle_off': !draft.baseTier.visible }"
                :title="draft.baseTier.visible ? 'Скрыть' : 'Показать'"
                @click="draft.baseTier.visible = !draft.baseTier.visible"
              >
                <IconEye
                  :closed="!draft.baseTier.visible"
                  class="density-legacy__tier-icon"
                />
              </button>
            </div>
            <div
              v-for="(tier, index) in draft.tiers"
              :key="index"
              class="density-legacy__tier"
            >
              <span class="density-legacy__tier-name">{{ index === 0 ? 'Средняя плотность' : 'Большая плотность' }}</span>
              <UiTermColorInput
                class="density-legacy__tier-color"
                :model-value="tier.color"
                @update:model-value="setTierColor(index, $event)"
              />
              <span class="density-legacy__tier-mult-label">Баз. плотность &times;</span>
              <input
                class="density-legacy__tier-input"
                type="number"
                :value="tier.multiplier"
                min="1"
                step="1"
                @change="setTierMultiplier(index, ($event.target as HTMLInputElement).value)"
              >
              <button
                type="button"
                class="density-legacy__tier-toggle"
                :class="{ 'density-legacy__tier-toggle_off': !tier.visible }"
                :title="tier.visible ? 'Скрыть' : 'Показать'"
                @click="toggleTierVisibility(index)"
              >
                <IconEye
                  :closed="!tier.visible"
                  class="density-legacy__tier-icon"
                />
              </button>
            </div>
          </div>
        </section>

        <section
          v-if="props.notificationSettings && props.soundSettings"
          class="density-legacy-section__group"
        >
          <h3 class="density-legacy-section__group-title">
            Уведомления
          </h3>
          <div class="density-legacy__notify">
            <UiTermSwitch
              v-for="tier in NOTIFICATION_TIERS"
              :key="tier.key"
              :model-value="props.notificationSettings[tier.key]"
              :label="tier.label"
              @update:model-value="emit('notificationToggle', tier.key, $event)"
            />
            <div
              v-for="sound in NOTIFICATION_SOUNDS"
              :key="sound.type"
              class="density-legacy__notify-row"
            >
              <span class="density-legacy__per-side-hint">{{ sound.label }}</span>
              <SoundPicker
                :model-value="props.soundSettings.sounds[sound.type]"
                :preview-volume="props.soundSettings.volume"
                @update:model-value="emit('soundSelect', sound.type, $event)"
              />
            </div>
            <UiTermSwitch
              :model-value="props.tgEnabled ?? false"
              label="Получать уведомления в Telegram"
              @update:model-value="emit('tgEnabledChange', $event)"
            />
            <template v-if="props.tgChart && props.tgEnabled">
              <UiTermSwitch
                data-testid="tg-chart-density-enabled"
                :model-value="props.tgChart.enabled"
                label="Показывать график в сообщении бота"
                @update:model-value="onTgChartEnabledChange"
              />
              <div
                v-if="props.tgChart.enabled"
                class="density-legacy__notify-row"
              >
                <span class="density-legacy__per-side-hint">Таймфрейм графика</span>
                <AppSettingsTgChartInterval
                  :model-value="props.tgChart.interval"
                  test-id="tg-chart-density-interval"
                  @update:model-value="onTgChartIntervalChange"
                />
              </div>
            </template>
          </div>
        </section>
      </div>

      <section class="density-legacy__overrides-section">
        <h3 class="density-legacy-section__group-title">
          Список индивидуальных настроек монет
        </h3>
        <div
          v-if="draft.symbolOverrides.length > 0"
          class="density-legacy__override-list custom-scrollbar"
        >
          <div
            v-for="(override, index) in draft.symbolOverrides"
            :key="override.baseAsset"
            class="density-legacy__override-item"
          >
            <div class="density-legacy__override-row">
              <span class="density-legacy__override-name">{{ override.baseAsset }}</span>
              <div class="density-legacy__override-vols">
                <label class="density-legacy__override-vol">
                  <span class="density-legacy__override-vol-tag">S</span>
                  <div class="density-legacy__vol-control density-legacy__vol-control_override">
                    <div
                      class="density-legacy__vol-bar"
                      :style="{ width: `${overrideVolProgress(override.baseAsset, override.minSizeSpot)}%` }"
                    />
                    <span class="density-legacy__vol-value">{{ formatVol(override.minSizeSpot) }}</span>
                    <input
                      class="density-legacy__vol-range"
                      type="range"
                      :min="overrideVolMin(override.baseAsset)"
                      :max="overrideVolMax(override.baseAsset)"
                      :step="VOL_STEP"
                      :value="override.minSizeSpot"
                      @input="setOverrideMinSize(index, 'spot', ($event.target as HTMLInputElement).value)"
                    >
                  </div>
                </label>
                <label class="density-legacy__override-vol">
                  <span class="density-legacy__override-vol-tag">F</span>
                  <div class="density-legacy__vol-control density-legacy__vol-control_override">
                    <div
                      class="density-legacy__vol-bar"
                      :style="{ width: `${overrideVolProgress(override.baseAsset, override.minSizeFutures)}%` }"
                    />
                    <span class="density-legacy__vol-value">{{ formatVol(override.minSizeFutures) }}</span>
                    <input
                      class="density-legacy__vol-range"
                      type="range"
                      :min="overrideVolMin(override.baseAsset)"
                      :max="overrideVolMax(override.baseAsset)"
                      :step="VOL_STEP"
                      :value="override.minSizeFutures"
                      @input="setOverrideMinSize(index, 'futures', ($event.target as HTMLInputElement).value)"
                    >
                  </div>
                </label>
              </div>
              <input
                class="density-legacy__mult-input"
                type="number"
                min="1"
                step="1"
                :placeholder="`×${draft.tiers[0].multiplier}`"
                :value="override.tier1Multiplier ?? ''"
                title="Множитель «Крупный объём №1» для этой монеты. Пусто — глобальный."
                @input="setOverrideTierMultiplier(index, 1, ($event.target as HTMLInputElement).value)"
              >
              <input
                class="density-legacy__mult-input"
                type="number"
                min="1"
                step="1"
                :placeholder="`×${draft.tiers[1].multiplier}`"
                :value="override.tier2Multiplier ?? ''"
                title="Множитель «Крупный объём №2» для этой монеты. Пусто — глобальный."
                @input="setOverrideTierMultiplier(index, 2, ($event.target as HTMLInputElement).value)"
              >
              <button
                type="button"
                class="density-legacy__tier-toggle"
                :class="{ 'density-legacy__tier-toggle_off': !override.visible }"
                :title="override.visible ? 'Скрыть' : 'Показать'"
                @click="toggleOverrideVisibility(index)"
              >
                <IconEye
                  :closed="!override.visible"
                  class="density-legacy__tier-icon"
                />
              </button>
              <button
                type="button"
                class="density-legacy__override-delete"
                title="Удалить"
                @click="removeOverride(index)"
              >
                <svg
                  viewBox="0 0 24 24"
                  class="density-legacy__tier-icon"
                >
                  <path
                    fill="currentColor"
                    d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"
                  />
                </svg>
              </button>
            </div>
            <div class="density-legacy__exchanges">
              <div
                v-for="exchange in DENSITY_EXCHANGES"
                :key="exchange.id"
                class="density-legacy__exchange"
              >
                <div
                  class="density-legacy__logo"
                  :title="exchange.label"
                >
                  <img
                    :src="exchange.logo"
                    :alt="exchange.label"
                    class="density-legacy__logo-img"
                  >
                </div>
                <div class="density-legacy__markets">
                  <label
                    v-for="market in exchange.markets"
                    :key="market.type"
                    class="density-legacy__market"
                  >
                    <span
                      class="density-legacy__checkbox"
                      :class="{ 'density-legacy__checkbox_checked': isOverrideExchangeChecked(index, exchange.id, market.type) }"
                      @click.prevent="toggleOverrideExchange(index, exchange.id, market.type)"
                    >
                      <svg
                        v-if="isOverrideExchangeChecked(index, exchange.id, market.type)"
                        viewBox="0 0 16 16"
                        class="density-legacy__check-icon"
                      >
                        <path
                          fill="currentColor"
                          d="M13.3 4.3a1 1 0 0 1 0 1.4l-6 6a1 1 0 0 1-1.4 0l-3-3a1 1 0 1 1 1.4-1.4L6.5 9.6l5.3-5.3a1 1 0 0 1 1.4 0z"
                        />
                      </svg>
                    </span>
                    <span class="density-legacy__market-label">{{ market.label }}</span>
                  </label>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div class="density-legacy__override-new">
          <div class="density-legacy__override-new-top">
            <UiTermCoinSelect
              v-model="selectedNewBaseAsset"
              :search="searchBaseAssets"
              menu-width="220px"
            >
              <template #trigger="{ open }">
                <button
                  type="button"
                  class="density-legacy__override-trigger"
                  :class="{ 'density-legacy__override-trigger_empty': !selectedNewBaseAsset }"
                  @click="open"
                >
                  {{ selectedNewBaseAsset || 'Выберите монету' }}
                </button>
              </template>
            </UiTermCoinSelect>
            <button
              type="button"
              class="density-legacy__override-add-btn"
              :disabled="!selectedNewBaseAsset"
              @click="addOverride"
            >
              + Добавить
            </button>
          </div>
        </div>
        <button
          type="button"
          class="density-legacy__reset-btn"
          @click="handleReset"
        >
          Сброс настроек
        </button>
      </section>
    </div>
  </div>
</template>

<style lang="scss">
.density-legacy-section {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.density-legacy-section__body {
  display: grid;
  grid-template-columns: 2fr 3fr;
  gap: 16px;
}

.density-legacy-section__left,
.density-legacy-section__right {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.density-legacy-section__left {
  border-right: 1px solid var(--app-border);
  padding-right: 16px;
}

.density-legacy-section__group {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.density-legacy-section__group-title {
  margin: 0 0 8px;
  font-size: 0.82rem;
  font-weight: 600;
  color: var(--app-text);
}


.density-legacy__exchanges {
  display: grid;
  grid-template-columns: repeat(3, auto);
  gap: 8px;
  justify-content: space-between;
}

.density-legacy__exchange {
  display: flex;
  align-items: center;
  gap: 6px;
}

.density-legacy__logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-soft);
  flex-shrink: 0;
}

.density-legacy__logo-img {
  width: 14px;
  height: 14px;
}

.density-legacy__markets {
  display: grid;
  gap: 2px;
}

.density-legacy__market {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 3px 6px;
  margin: 0 -6px;
  border-radius: var(--app-radius-sm);
  cursor: pointer;
  user-select: none;
  transition: background 0.1s ease;

  &:hover {
    background: var(--app-surface-strong);
  }
}

.density-legacy__checkbox {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-soft);
  color: transparent;
  transition: background 0.15s, border-color 0.15s, color 0.15s;
  cursor: pointer;
}

.density-legacy__checkbox:hover {
  border-color: var(--app-muted);
}

.density-legacy__checkbox_checked {
  background: var(--app-accent);
  border-color: var(--app-accent);
  color: #fff;
}

.density-legacy__check-icon {
  width: 10px;
  height: 10px;
}

.density-legacy__market-label {
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--app-muted);
  letter-spacing: 0.04em;
}

.density-legacy__min-sizes {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.density-legacy__min-size-row {
  display: grid;
  grid-template-columns: auto auto 1fr;
  align-items: center;
  column-gap: 8px;
  row-gap: 4px;
  padding: 4px 8px;
  margin: 0 -8px;
  border-radius: var(--app-radius-sm);
  transition: background 0.1s ease;

  &:hover {
    background: var(--app-surface-strong);
  }
}

.density-legacy__min-size-row .density-legacy__logo {
  grid-column: 1;
  grid-row: 1 / 3;
  align-self: stretch;
  width: auto;
  height: auto;
  aspect-ratio: 1;
}

.density-legacy__min-size-row .density-legacy__logo-img {
  width: 28px;
  height: 28px;
}

.density-legacy__min-size-row .density-legacy__vol-control {
  width: 100%;
}

.density-legacy__min-size-label {
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--app-muted);
  width: 14px;
  text-align: center;
  flex-shrink: 0;
}

.density-legacy__vol-control {
  position: relative;
  display: flex;
  align-items: center;
  height: 24px;
  width: 76px;
  padding: 0 6px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: color-mix(in srgb, var(--app-surface), #000 8%);
  overflow: hidden;
  box-sizing: border-box;
}

.density-legacy__vol-control_override {
  flex: 1;
}

.density-legacy__vol-bar {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--app-accent);
}

.density-legacy__vol-value {
  position: relative;
  z-index: 1;
  font-size: 0.72rem;
  color: var(--app-text);
  pointer-events: none;
  user-select: none;
  white-space: nowrap;
}

.density-legacy__vol-range {
  position: absolute;
  inset: 0;
  z-index: 2;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: ew-resize;
  appearance: none;
  margin: 0;
}

.density-legacy__filters,
.density-legacy__notify {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.density-legacy__notify-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.density-legacy__per-side {
  display: flex;
  align-items: center;
  gap: 8px;
}

.density-legacy__per-side-hint {
  font-size: 0.72rem;
  color: var(--app-muted);
}

.density-legacy__tiers {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.density-legacy__tier {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}

.density-legacy__tier-name {
  font-size: 0.76rem;
  font-weight: 500;
  color: var(--app-text);
  white-space: nowrap;
}

.density-legacy__tier-mult-label {
  font-size: 0.72rem;
  color: var(--app-muted);
  white-space: nowrap;
}

.density-legacy__tier-color {
  --ui-term-color-input-width: 22px;
  --ui-term-color-input-height: 22px;
}

.density-legacy__tier-input {
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg);
  color: var(--app-text);
  height: 22px;
  padding: 0 4px;
  font-size: 0.76rem;
  width: 40px;
  box-sizing: border-box;
  text-align: center;
  appearance: textfield;
  -moz-appearance: textfield;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }
}

.density-legacy__tier-input:focus {
  outline: none;
  border-color: color-mix(in srgb, var(--app-accent), white 22%);
}

.density-legacy__tier-toggle {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-text);
  cursor: pointer;
  flex-shrink: 0;
}

.density-legacy__tier-toggle:hover {
  background: var(--app-bg-soft);
}

.density-legacy__tier-toggle_off {
  color: var(--app-muted);
  opacity: 0.5;
}

.density-legacy__tier-icon {
  width: 14px;
  height: 14px;
}

.density-legacy__overrides-section {
  grid-column: 1 / -1;
  border-top: 1px solid var(--app-border);
  padding-top: 16px;
  min-width: 0;
  overflow: hidden;
}

.density-legacy__override-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 16px;
}

.density-legacy__override-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 6px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg);
}

.density-legacy__override-item .density-legacy__exchanges,
.density-legacy__override-new .density-legacy__exchanges {
  grid-template-columns: repeat(6, auto);
}

.density-legacy__override-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.density-legacy__override-vols {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.density-legacy__override-vol {
  display: flex;
  align-items: center;
  gap: 4px;
}

.density-legacy__override-vol-tag {
  width: 10px;
  flex-shrink: 0;
  font-size: 0.66rem;
  font-weight: 600;
  color: var(--app-muted);
  text-align: center;
}

.density-legacy__override-name {
  font-size: 0.76rem;
  font-weight: 600;
  color: var(--app-text);
  min-width: 44px;
  flex-shrink: 0;
}

.density-legacy__mult-input {
  width: 52px;
  height: 22px;
  padding: 0 6px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-text);
  font-size: 0.74rem;
  font-family: inherit;
  font-variant-numeric: tabular-nums;
  text-align: center;
  flex-shrink: 0;
  appearance: textfield;
  -moz-appearance: textfield;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }

  &::placeholder {
    color: var(--app-muted);
  }

  &:focus {
    outline: none;
    border-color: var(--app-accent);
  }
}

.density-legacy__override-delete {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  flex-shrink: 0;
  margin-left: auto;
}

.density-legacy__override-delete:hover {
  color: var(--app-text);
  background: var(--app-bg-soft);
}

.density-legacy__override-new {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  border: 1px dashed var(--app-border);
  border-radius: var(--app-radius-sm);
}

.density-legacy__override-new-top {
  display: flex;
  align-items: center;
  gap: 8px;
}

.density-legacy__override-trigger {
  flex: 1;
  min-width: 0;
  height: 32px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg);
  color: var(--app-text);
  padding: 0 8px;
  font-size: 0.82rem;
  line-height: 1;
  text-align: left;
  cursor: pointer;
  box-sizing: border-box;
}

.density-legacy__override-trigger:hover {
  border-color: var(--app-muted);
}

.density-legacy__override-trigger_empty {
  color: var(--app-muted);
}

.density-legacy__override-add-btn {
  height: 32px;
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  background: var(--app-accent);
  color: #fff;
  font-size: 0.82rem;
  font-weight: 600;
  line-height: 1;
  cursor: pointer;
  padding: 0 16px;
  white-space: nowrap;
  flex-shrink: 0;
}

.density-legacy__override-add-btn:hover:not(:disabled) {
  background: color-mix(in srgb, var(--app-accent), white 12%);
}

.density-legacy__override-add-btn:disabled {
  border: 1px dashed var(--app-border);
  background: transparent;
  color: var(--app-muted);
  font-weight: 400;
  opacity: 0.5;
  cursor: default;
}

.density-legacy__reset-btn {
  border: none;
  background: transparent;
  color: var(--app-muted);
  font-size: 0.78rem;
  cursor: pointer;
  padding: 4px 0;
}

.density-legacy__reset-btn:hover {
  color: var(--app-text);
}


.app-page_mobile {
  & .density-legacy-section__body {
    grid-template-columns: minmax(0, 1fr);
  }

  & .density-legacy-section__left {
    padding: 0 0 16px;
    border-right: 0;
    border-bottom: 1px solid var(--app-border);
  }
}
</style>
