<script setup lang="ts">
import { computed, inject, reactive } from 'vue'
import type { DensityMode } from '@/shared/api/types'
import { useDensityMode } from '@/shared/composables/useDensityMode'
import { DensityWorkspaceContextKey, widgetDensityMode } from '../model/density/workspaceContext'
import { DENSITY_MODE_OPTIONS } from '../model/density/view'
import { UiTermMultiSelect, UiTermNumberInput, UiTermSegmented, UiTermSelect, UiTermSwitch, UiTermTooltip, type UiTermMultiSelectOption } from '@/shared/ui/terminal'
import { FEED_CATEGORIES, FEED_CATEGORY_LABELS, type FeedCategory } from '../model/useEventFeed'
import { useEventMergeSettings } from '@/shared/composables/useEventMergeSettings'
import { serverImpulseMinPercent } from '../model/impulseThresholds'
import type { WidgetInstance } from '../model/useWorkspaces'
import {
  exchangeOptionsOf,
  hasExchangeFilter,
  IMPULSE_KINDS,
  LEVEL_SUBTYPES,
  MERGE_EXCHANGE_OPTIONS,
  readAllCategoryExchanges,
  readAllCategoryParams,
  readCategoryExchanges,
  readCategoryParams,
  readMergeSettings,
  type CategoryParams,
} from '../model/eventFeedConfig'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
}>()

const { settings: globalMergeSettings } = useEventMergeSettings()

const draft = reactive<Record<string, unknown>>({ ...props.widget.config })

const setDraft = (patch: Record<string, unknown>): void => {
  Object.assign(draft, patch)
}

const OWNED_CONFIG_KEYS = [
  'categoryExchanges',
  'categoryParams',
  'mergeEnabled',
  'mergeWindowSec',
  'mergePrimaryExchange',
  'densityMode',
] as const

const ctx = inject(DensityWorkspaceContextKey, null)
const { densityMode: globalDensityMode } = useDensityMode()

const draftDensityMode = computed<DensityMode>(() => widgetDensityMode(draft, ctx?.mode.value ?? globalDensityMode.value))

const save = (): void => {
  const patch: Record<string, unknown> = {}
  for (const key of OWNED_CONFIG_KEYS) patch[key] = draft[key]
  emit('update:config', patch)
}

const resetToDefaults = (): void => {
  for (const key of OWNED_CONFIG_KEYS) draft[key] = undefined
}

defineExpose({ save, resetToDefaults })

const merge = computed(() => readMergeSettings(draft, globalMergeSettings))

const settingsCategories = computed<FeedCategory[]>(() => [...FEED_CATEGORIES])

const paramsOf = (category: string): CategoryParams =>
  readCategoryParams(draft, category)

const setParam = (category: string, patch: Record<string, unknown>): void => {
  const map = readAllCategoryParams(draft)
  const stored = map[category]
  const current = stored && typeof stored === 'object' && !Array.isArray(stored)
    ? { ...stored as Record<string, unknown> }
    : {}
  map[category] = { ...current, ...patch }
  setDraft({ categoryParams: map })
}

const onAmountChange = (category: string, value: number | null): void => {
  setParam(category, { minAmount: value === null ? 0 : Math.max(0, Math.floor(value)) })
}

const onPercentChange = (category: string, value: number | null): void => {
  const min = category.startsWith('impulse:') ? serverImpulseMinPercent(category) : 0
  setParam(category, { minPercent: value === null ? min : Math.max(min, value) })
}

const onDurationChange = (category: string, value: number | null): void => {
  setParam(category, { maxDurationMin: value === null ? 0 : Math.max(0, Math.floor(value)) })
}

const LEVEL_SUBTYPE_OPTIONS: UiTermMultiSelectOption[] = LEVEL_SUBTYPES.map((subtype) => ({ value: subtype.key, label: subtype.label }))

const setSubtypes = (category: FeedCategory, next: string[]): void => {
  setParam(category, { subtypes: next })
}

const exchangesOf = (category: FeedCategory): string[] =>
  readCategoryExchanges(draft, category)

const exchangeSelectOptionsOf = (category: FeedCategory): UiTermMultiSelectOption[] =>
  exchangeOptionsOf(category).map((exchange) => ({ value: exchange.key, label: exchange.label, icon: exchange.icon }))

const setExchanges = (category: FeedCategory, next: string[]): void => {
  const map = readAllCategoryExchanges(draft)
  map[category] = next
  setDraft({ categoryExchanges: map })
}

const onMergeWindowChange = (value: number | null): void => {
  if (value === null || !Number.isFinite(value) || value <= 0) return
  setDraft({ mergeWindowSec: value })
}

const onMergePrimaryChange = (value: string): void => {
  const next = MERGE_EXCHANGE_OPTIONS.find((option) => option.value === value)
  if (!next) return
  setDraft({ mergePrimaryExchange: next.value })
}
</script>

<template>
  <div class="ws-feed-settings">
    <section
      v-for="category in settingsCategories"
      :key="category"
      class="ws-feed-settings__section"
    >
      <span class="ws-feed-settings__title">{{ FEED_CATEGORY_LABELS[category] }}</span>

      <div
        v-if="category === 'density'"
        class="ws-feed-settings__row"
        data-testid="feed-density-mode"
      >
        <span class="ws-feed-settings__label">режим</span>
        <UiTermSegmented
          :model-value="draftDensityMode"
          :options="DENSITY_MODE_OPTIONS"
          variant="toggle"
          @update:model-value="setDraft({ densityMode: $event === 'v2' ? 'v2' : 'legacy' })"
        />
      </div>

      <div
        v-if="hasExchangeFilter(category)"
        class="ws-feed-settings__row"
      >
        <span class="ws-feed-settings__label">биржи</span>
        <UiTermMultiSelect
          class="ws-feed-settings__select"
          :model-value="exchangesOf(category)"
          :options="exchangeSelectOptionsOf(category)"
          placeholder="Биржи не выбраны"
          :data-testid="`feed-exchanges-${category}`"
          @update:model-value="setExchanges(category, $event)"
        />
      </div>

      <template v-if="category === 'impulse'">
        <div
          v-for="kind in IMPULSE_KINDS"
          :key="kind.key"
          class="ws-feed-settings__row"
        >
          <span class="ws-feed-settings__label">{{ kind.label }}</span>
          <template v-if="kind.key === '1s'">
            <span class="ws-feed-settings__label ws-feed-settings__label_inline">объём ≥</span>
            <UiTermNumberInput
              :model-value="paramsOf(`impulse:${kind.key}`).minAmount"
              :min="0"
              :step="10000"
              width="104px"
              @update:model-value="onAmountChange(`impulse:${kind.key}`, $event)"
            />
            <span class="ws-feed-settings__unit">$</span>
          </template>
          <span class="ws-feed-settings__label ws-feed-settings__label_inline">движение ≥</span>
          <UiTermNumberInput
            :model-value="paramsOf(`impulse:${kind.key}`).minPercent"
            :min="serverImpulseMinPercent(kind.key)"
            :step="0.5"
            width="76px"
            @update:model-value="onPercentChange(`impulse:${kind.key}`, $event)"
          />
          <span class="ws-feed-settings__unit">%</span>
        </div>

        <div class="ws-feed-settings__subsection">
          <UiTermSwitch
            :model-value="merge.enabled"
            label="Склеивать одинаковые импульсы с разных бирж"
            hint="Импульс по одной монете, пришедший с нескольких бирж в пределах окна, показывается одной строкой"
            @update:model-value="setDraft({ mergeEnabled: $event })"
          />
          <div class="ws-feed-settings__row">
            <span class="ws-feed-settings__label">окно</span>
            <UiTermNumberInput
              :model-value="merge.window_sec"
              :min="0.1"
              :step="0.5"
              width="76px"
              :disabled="!merge.enabled"
              @update:model-value="onMergeWindowChange"
            />
            <span class="ws-feed-settings__unit">с</span>
            <span class="ws-feed-settings__label ws-feed-settings__label_inline">приоритетная биржа</span>
            <UiTermTooltip
              text="Когда импульс пришёл с нескольких бирж, в строке остаются цифры приоритетной биржи — цена, объём и символ. Остальные биржи показываются мелкими логотипами рядом."
              placement="top-center"
            >
              <span
                class="ws-feed-settings__hint"
                aria-hidden="true"
              >?</span>
            </UiTermTooltip>
            <UiTermSelect
              :model-value="merge.primary_exchange"
              :options="MERGE_EXCHANGE_OPTIONS"
              :disabled="!merge.enabled"
              @update:model-value="onMergePrimaryChange"
            />
          </div>
        </div>
      </template>

      <div
        v-if="category === 'bigtrade'"
        class="ws-feed-settings__row"
      >
        <span class="ws-feed-settings__label">объём ≥</span>
        <UiTermNumberInput
          :model-value="paramsOf(category).minAmount"
          :min="0"
          :step="10000"
          width="104px"
          @update:model-value="onAmountChange(category, $event)"
        />
        <span class="ws-feed-settings__unit">$</span>
        <span class="ws-feed-settings__label ws-feed-settings__label_inline">движение ≥</span>
        <UiTermNumberInput
          :model-value="paramsOf(category).minPercent"
          :min="0"
          :step="0.5"
          width="76px"
          @update:model-value="onPercentChange(category, $event)"
        />
        <span class="ws-feed-settings__unit">%</span>
      </div>

      <div
        v-if="category === 'level'"
        class="ws-feed-settings__row"
      >
        <span class="ws-feed-settings__label">события</span>
        <UiTermMultiSelect
          class="ws-feed-settings__select"
          :model-value="paramsOf(category).subtypes"
          :options="LEVEL_SUBTYPE_OPTIONS"
          placeholder="Выберите события"
          :min-selected="1"
          :data-testid="`feed-subtypes-${category}`"
          @update:model-value="setSubtypes(category, $event)"
        />
      </div>

      <div
        v-if="category === 'twap'"
        class="ws-feed-settings__row"
      >
        <span class="ws-feed-settings__label">объём ≥</span>
        <UiTermNumberInput
          :model-value="paramsOf(category).minAmount"
          :min="0"
          :step="10000"
          width="104px"
          @update:model-value="onAmountChange(category, $event)"
        />
        <span class="ws-feed-settings__unit">$</span>
        <span class="ws-feed-settings__label ws-feed-settings__label_inline">длительность ≤</span>
        <UiTermNumberInput
          :model-value="paramsOf(category).maxDurationMin"
          :min="0"
          :step="5"
          width="76px"
          @update:model-value="onDurationChange(category, $event)"
        />
        <span class="ws-feed-settings__unit">мин</span>
      </div>
    </section>

  </div>
</template>

<style lang="scss">
.ws-feed-settings {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.ws-feed-settings__section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 12px 14px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-md);
  background: color-mix(in srgb, var(--app-surface), black 6%);
}

.ws-feed-settings__title {
  color: var(--app-text);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.ws-feed-settings__row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}

.ws-feed-settings__select {
  flex: 1 1 280px;
}

.ws-feed-settings__label {
  flex-shrink: 0;
  color: var(--app-muted);
  font-size: 12px;
}

.ws-feed-settings__row > .ws-feed-settings__label:first-child {
  width: 76px;
}

.ws-feed-settings__label_inline {
  margin-left: 8px;
  width: auto;
}

.ws-feed-settings__unit {
  flex-shrink: 0;
  margin-left: -4px;
  color: var(--app-muted);
  font-size: 12px;
}

.ws-feed-settings__hint {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: 1px solid var(--app-border);
  border-radius: 50%;
  color: var(--app-muted);
  font-size: 10px;
  cursor: help;
}

.ws-feed-settings__subsection {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 4px;
  padding-top: 10px;
  border-top: 1px solid var(--app-border);
}

</style>
