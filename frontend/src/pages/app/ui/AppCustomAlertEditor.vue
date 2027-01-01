<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type {
  CustomAlertCatalog,
  CustomAlertCondition,
  CustomAlertLogic,
  CustomAlertMetricSpec,
  CustomAlertOp,
  CustomAlertPayload,
} from '@/shared/api/types'
import { NONE_SOUND_ID } from '@/shared/composables'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import SymbolListPicker from '@/shared/ui/symbol-list-picker/ui/SymbolListPicker.vue'
import LinkGroupPicker from './LinkGroupPicker.vue'
import SoundPicker from './SoundPicker.vue'
import AppSettingsTgChartInterval from './AppSettingsTgChartInterval.vue'
import { UiTermMultiSelect, UiTermSelect, UiTermTooltip } from '@/shared/ui/terminal'
import type { UiTermMultiSelectOption, UiTermSelectOption } from '@/shared/ui/terminal'
import type { Exchange } from '@/shared/api'
import { EXCHANGE_LABELS, EXCHANGE_LOGOS, toExchangeKey } from '@/shared/lib/exchange'

const props = defineProps<{
  catalog: CustomAlertCatalog
  initial: CustomAlertPayload
  maxConditions: number
  telegramLinked: boolean
  searchIndex: SearchableSymbolGroup[]
  saving: boolean
  error: string | null
}>()

const emit = defineEmits<{
  save: [payload: CustomAlertPayload]
  cancel: []
}>()

const clone = (payload: CustomAlertPayload): CustomAlertPayload => ({
  ...payload,
  markets: [...payload.markets],
  base_assets: [...payload.base_assets],
  excluded_base_assets: [...payload.excluded_base_assets],
  sound_id: payload.sound_id,
  repeat_while_active: payload.repeat_while_active,
  open_tigertrade: payload.open_tigertrade,
  open_vataga: payload.open_vataga,
  tigertrade_link_group: payload.tigertrade_link_group,
  conditions: payload.conditions.map((c) => ({ ...c, direction: c.direction ?? 'any' })),
})

const draft = ref<CustomAlertPayload>(clone(props.initial))

watch(
  () => props.initial,
  (next) => {
    draft.value = clone(next)
  },
)

const onSoundChange = (value: string): void => {
  draft.value.sound_id = value === NONE_SOUND_ID ? '' : value
}

const onBaseAssetsChange = (value: string[]): void => {
  draft.value.base_assets = value
  draft.value.excluded_base_assets = draft.value.excluded_base_assets.filter(
    (asset) => !value.includes(asset),
  )
}

const onExcludedAssetsChange = (value: string[]): void => {
  draft.value.excluded_base_assets = value.filter(
    (asset) => !draft.value.base_assets.includes(asset),
  )
}

const VOLUME_MIN = 0
const VOLUME_MAX = 500_000_000
const VOLUME_STEP = 5_000_000

const canAddCondition = computed(() => draft.value.conditions.length < props.maxConditions)

const volumeProgress = computed(
  () => ((draft.value.min_volume24h_usd - VOLUME_MIN) / (VOLUME_MAX - VOLUME_MIN)) * 100,
)

const formatVolume = (value: number): string => {
  if (value <= 0) return 'любой'
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, '')}M$`
  return `${Math.round(value / 1_000)}K$`
}

const onTelegramToggle = (event: Event): void => {
  const input = event.target as HTMLInputElement
  draft.value.telegram_enabled = input.checked
}

const windowSupportsRatio = (window: string): boolean =>
  props.catalog.windows.find((w) => w.window === window)?.supports_ratio ?? false

const opsForCondition = (condition: CustomAlertCondition): CustomAlertOp[] => {
  const ops = props.catalog.metrics.find((m) => m.metric === condition.metric)?.ops ?? []
  if (isSymbolLevel(condition.metric)) return ops
  return ops.filter((op) => op !== 'ratio_gt' || windowSupportsRatio(condition.window))
}

const opsForMetric = (metric: string): CustomAlertOp[] =>
  props.catalog.metrics.find((m) => m.metric === metric)?.ops ?? []

const unitForMetric = (metric: string): string =>
  props.catalog.metrics.find((m) => m.metric === metric)?.unit ?? ''

interface ValueConstraints {
  min: number
  max: number
  step: number
}

const valueConstraints = (condition: CustomAlertCondition): ValueConstraints => {
  if (condition.op === 'ratio_gt') return { min: 1.1, max: 1000, step: 0.5 }

  const spec = props.catalog.metrics.find((m) => m.metric === condition.metric)
  if (spec?.min_value !== undefined && spec.max_value !== undefined) {
    return { min: spec.min_value, max: spec.max_value, step: 0.05 }
  }

  const unit = unitForMetric(condition.metric)
  if (unit === 'percent') return { min: 0.0001, max: 1000, step: 0.01 }
  if (unit === 'count') return { min: 1, max: 1_000_000, step: 1 }
  return { min: 0.0001, max: 1_000_000_000, step: 1000 }
}

const clampValue = (index: number, raw: string): void => {
  const condition = draft.value.conditions[index]
  if (!condition) return

  const limits = valueConstraints(condition)
  const parsed = Number(raw)
  if (!Number.isFinite(parsed)) {
    condition.value = limits.min
    return
  }
  condition.value = Math.min(limits.max, Math.max(limits.min, parsed))
}

const metricOptions = computed<UiTermSelectOption[]>(() =>
  props.catalog.metrics.map((metric) => ({ value: metric.metric, label: metric.label })))

const marketExchange = (market: string): Exchange | null => {
  const [exchange, marketType] = market.split(':')
  return exchange && marketType ? toExchangeKey(exchange, marketType) : null
}

const marketOptions = computed<UiTermMultiSelectOption[]>(() =>
  props.catalog.markets.map((spec) => {
    const exchange = marketExchange(spec.market)
    return {
      value: spec.market,
      label: exchange ? EXCHANGE_LABELS[exchange] : spec.label,
      icon: exchange ? EXCHANGE_LOGOS[exchange] : undefined,
    }
  }))

const windowOptions = computed<UiTermSelectOption[]>(() =>
  props.catalog.windows.map((window) => ({ value: window.window, label: `за ${window.label}` })))

const opOptions = (condition: CustomAlertCondition): UiTermSelectOption[] =>
  opsForCondition(condition).map((op) => ({ value: op, label: opLabel(condition.metric, op) }))

const LOGIC_OPTIONS: readonly UiTermSelectOption[] = [
  { value: 'all', label: 'все условия' },
  { value: 'any', label: 'любое условие' },
]

const directionOptions = computed<UiTermSelectOption[]>(() =>
  props.catalog.directions.map((direction) => ({
    value: direction.key,
    label: `движение: ${direction.label}`,
  })))

const onDirectionChange = (index: number, value: string): void => {
  const condition = draft.value.conditions[index]
  if (!condition) return
  condition.direction = value === 'up' || value === 'down' ? value : 'any'
}

const isSymbolLevel = (metric: string): boolean =>
  props.catalog.symbol_level_metrics.includes(metric)

const directionApplies = (metric: string): boolean =>
  props.catalog.direction_metrics.includes(metric)

const metricLabelOf = (metric: string): string =>
  props.catalog.metrics.find((m) => m.metric === metric)?.label ?? metric

const windowLabelOf = (window: string): string =>
  props.catalog.windows.find((w) => w.window === window)?.label ?? window

const metricDescription = (metric: string): string =>
  props.catalog.metrics.find((m) => m.metric === metric)?.description ?? ''

const metricSpec = (metric: string): CustomAlertMetricSpec | undefined =>
  props.catalog.metrics.find((m) => m.metric === metric)

const opLabel = (metric: string, op: string): string =>
  metricSpec(metric)?.op_labels?.[op] ?? props.catalog.ops[op] ?? op

const opDescription = (metric: string, op: string): string =>
  metricSpec(metric)?.op_descriptions?.[op] ?? props.catalog.op_descriptions[op] ?? ''

const TRADE_DERIVED = new Set(['buy_volume_usd', 'sell_volume_usd', 'delta_usd', 'trade_count', 'max_trade_usd'])

const accumulatingMarkets = (condition: CustomAlertCondition): string[] => {
  if (!TRADE_DERIVED.has(condition.metric)) return []
  return draft.value.markets.filter((market) =>
    (props.catalog.incomplete_windows[market] ?? []).includes(condition.window),
  )
}

const marketLabel = (market: string): string =>
  props.catalog.markets.find((m) => m.market === market)?.label ?? market

const conditionTooltip = (condition: CustomAlertCondition): string => {
  const parts = [metricDescription(condition.metric), opDescription(condition.metric, condition.op)]
  return parts.filter((p) => p.length > 0).join(' ')
}

const valueHint = (condition: CustomAlertCondition): string => {
  if (condition.op === 'ratio_gt') return 'раз'
  return props.catalog.metrics.find((m) => m.metric === condition.metric)?.value_suffix ?? ''
}

const addCondition = (): void => {
  const metric = props.catalog.metrics[0]
  const window = props.catalog.windows[0]
  if (!metric || !window) return
  const condition: CustomAlertCondition = {
    metric: metric.metric,
    window: window.window,
    op: metric.ops[0] ?? 'gt',
    value: 0,
    direction: 'any',
  }
  condition.value = valueConstraints(condition).min
  draft.value.conditions.push(condition)
}

const removeCondition = (index: number): void => {
  draft.value.conditions.splice(index, 1)
}

const clampCooldown = (raw: string): void => {
  const parsed = Number(raw)
  if (!Number.isFinite(parsed)) {
    draft.value.cooldown_sec = props.catalog.cooldown_min_sec
    return
  }
  draft.value.cooldown_sec = Math.min(86_400, Math.max(props.catalog.cooldown_min_sec, Math.round(parsed)))
}

const normalizeConditionValue = (index: number): void => {
  const condition = draft.value.conditions[index]
  if (!condition) return
  const limits = valueConstraints(condition)
  condition.value = Math.min(limits.max, Math.max(limits.min, condition.value))
}

const onMetricChange = (index: number, metric: string): void => {
  const condition = draft.value.conditions[index]
  if (!condition) return
  condition.metric = metric
  const ops = opsForMetric(metric)
  if (!ops.includes(condition.op)) {
    condition.op = ops[0] ?? 'gt'
  }
  normalizeConditionValue(index)
}

const onWindowChange = (index: number, window: string): void => {
  const condition = draft.value.conditions[index]
  if (!condition) return
  condition.window = window
  const ops = opsForCondition(condition)
  if (!ops.includes(condition.op)) {
    condition.op = ops[0] ?? 'gt'
    normalizeConditionValue(index)
  }
}

const onOpChange = (index: number, op: string): void => {
  const condition = draft.value.conditions[index]
  if (!condition) return
  condition.op = op as CustomAlertOp
  normalizeConditionValue(index)
}

const validationError = computed((): string | null => {
  if (!draft.value.name.trim()) return 'Укажите название'
  if (draft.value.markets.length === 0) return 'Выберите хотя бы одну биржу'
  if (draft.value.conditions.length === 0) return 'Добавьте хотя бы одно условие'
  for (const condition of draft.value.conditions) {
    const limits = valueConstraints(condition)
    if (!Number.isFinite(condition.value)) return 'Укажите значение условия'
    if (condition.value < limits.min || condition.value > limits.max) {
      return 'Значение условия вне допустимого диапазона'
    }
  }
  if (draft.value.cooldown_sec < props.catalog.cooldown_min_sec) {
    return `Пауза не может быть меньше ${props.catalog.cooldown_min_sec} секунд`
  }
  return null
})

const onSave = (): void => {
  if (validationError.value) return
  emit('save', clone(draft.value))
}
</script>

<template>
  <div class="custom-alert-editor">
    <section class="custom-alert-editor__section">
      <div class="custom-alert-editor__row">
        <span class="custom-alert-editor__label">Название</span>
        <input
          v-model="draft.name"
          class="custom-alert-editor__input custom-alert-editor__input_name"
          type="text"
          :maxlength="catalog.name_max_len"
          placeholder="Всплеск объёма"
        >
      </div>
    </section>

    <section class="custom-alert-editor__section">
      <div class="custom-alert-editor__group-title">
        Условия
        <UiTermTooltip
          text="Алерт срабатывает в момент, когда условие начинает выполняться. Пока оно продолжает выполняться, повторных уведомлений не будет."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </div>

      <div class="custom-alert-editor__conditions">
        <div
          v-for="(condition, index) in draft.conditions"
          :key="index"
          class="custom-alert-editor__condition"
          :class="{
            'custom-alert-editor__condition_now': isSymbolLevel(condition.metric),
            'custom-alert-editor__condition_no-direction': !directionApplies(condition.metric),
          }"
        >
      <UiTermSelect
        class="custom-alert-editor__select"
        :model-value="condition.metric"
        :options="metricOptions"
        @update:model-value="onMetricChange(index, $event)"
      />

      <UiTermSelect
        v-if="!isSymbolLevel(condition.metric)"
        class="custom-alert-editor__select"
        :model-value="condition.window"
        :options="windowOptions"
        @update:model-value="onWindowChange(index, $event)"
      />
      <UiTermTooltip
        v-else
        text="Эта метрика описывает монету в целом и не считается за отрезок времени — сравнивается текущее значение."
        placement="bottom-start"
      >
        <span class="custom-alert-editor__window-na">сейчас</span>
      </UiTermTooltip>

      <UiTermSelect
        class="custom-alert-editor__select"
        :model-value="condition.op"
        :options="opOptions(condition)"
        @update:model-value="onOpChange(index, $event)"
      />

      <input
        class="custom-alert-editor__input custom-alert-editor__input_value"
        type="number"
        :min="valueConstraints(condition).min"
        :max="valueConstraints(condition).max"
        :step="valueConstraints(condition).step"
        :value="condition.value"
        @change="clampValue(index, ($event.target as HTMLInputElement).value)"
      >

      <span class="custom-alert-editor__suffix">{{ valueHint(condition) }}</span>

      <UiTermTooltip
        v-if="directionApplies(condition.metric)"
        text="Куда шла цена за тот же отрезок. «Рост» — условие сработает только если цена выросла, «падение» — только если упала. Сама метрика знака не имеет, поэтому направление задаётся отдельно."
        placement="bottom-end"
      >
        <UiTermSelect
          class="custom-alert-editor__select"
          :model-value="condition.direction ?? 'any'"
          :options="directionOptions"
          @update:model-value="onDirectionChange(index, $event)"
        />
      </UiTermTooltip>
      <span
        v-else
        class="custom-alert-editor__window-na"
      />

      <span class="custom-alert-editor__condition-tail">
        <UiTermTooltip
          :text="conditionTooltip(condition)"
          placement="left"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
        <button
          type="button"
          class="custom-alert-editor__remove"
          :class="{ 'custom-alert-editor__remove_hidden': draft.conditions.length < 2 }"
          aria-label="Убрать условие"
          @click="removeCondition(index)"
        >×</button>
      </span>
        </div>
      </div>

    <div class="custom-alert-editor__condition-actions">
      <button
        type="button"
        class="custom-alert-editor__add"
        :disabled="!canAddCondition"
        @click="addCondition"
      >+ Добавить условие</button>
      <label
        v-if="draft.conditions.length > 1"
        class="custom-alert-editor__logic"
      >
        <span>Срабатывать когда</span>
        <UiTermTooltip
          text="«Все условия» — уведомление придёт, только если выполнены одновременно все. «Любое» — достаточно одного."
          placement="bottom-end"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
        <UiTermSelect
          class="custom-alert-editor__select"
          :model-value="draft.logic"
          :options="LOGIC_OPTIONS"
          @update:model-value="draft.logic = $event === 'any' ? 'any' : 'all'"
        />
      </label>
    </div>

    </section>

    <section class="custom-alert-editor__section">
      <div class="custom-alert-editor__group-title">
        Где искать
        <UiTermTooltip
          text="Одно правило может следить сразу за несколькими биржами. Монета указывается один раз — совпадёт с её парой на каждой выбранной бирже."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </div>

    <UiTermMultiSelect
      v-model="draft.markets"
      :options="marketOptions"
      placeholder="Выберите биржи"
      data-testid="custom-alert-markets"
    />

    <SymbolListPicker
      :model-value="draft.base_assets"
      :search-index="searchIndex"
      title="Монеты"
      tooltip="Если список пуст — правило работает по всем монетам. Если в списке есть монеты — только по ним."
      placeholder="Добавить монету"
      remove-aria-prefix="Убрать из правила:"
      match-mode="base_asset"
      @update:model-value="onBaseAssetsChange"
    />

    <SymbolListPicker
      :model-value="draft.excluded_base_assets"
      :search-index="searchIndex"
      title="Исключить монеты"
      tooltip="Правило не будет срабатывать по этим монетам. Удобно, когда следишь за всем рынком, но отдельные монеты шумят."
      placeholder="Исключить монету"
      remove-aria-prefix="Убрать из исключений:"
      match-mode="base_asset"
      @update:model-value="onExcludedAssetsChange"
    />

    <div class="custom-alert-editor__row">
      <span class="custom-alert-editor__label">
        Объём за сутки не ниже
        <UiTermTooltip
          text="Отсекает неликвид: монеты с меньшим суточным оборотом правило проверять не будет. На них любое движение выглядит как аномалия."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </span>
      <div class="custom-alert-editor__vol-control">
        <div
          class="custom-alert-editor__vol-bar"
          :style="{ width: `${volumeProgress}%` }"
        />
        <span class="custom-alert-editor__vol-value">{{ formatVolume(draft.min_volume24h_usd) }}</span>
        <input
          class="custom-alert-editor__vol-range"
          type="range"
          :min="VOLUME_MIN"
          :max="VOLUME_MAX"
          :step="VOLUME_STEP"
          :value="draft.min_volume24h_usd"
          @input="draft.min_volume24h_usd = Number(($event.target as HTMLInputElement).value)"
        >
      </div>
    </div>

    </section>

    <section class="custom-alert-editor__section">
      <div class="custom-alert-editor__group-title">Уведомления</div>

    <div class="custom-alert-editor__row">
      <span class="custom-alert-editor__label">
        Не чаще одного раза в
        <UiTermTooltip
          text="Пауза считается отдельно по каждой монете. Если правило сработало по BTC, уведомления по ETH это не задержит."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </span>
      <span class="custom-alert-editor__control">
        <input
          class="custom-alert-editor__input custom-alert-editor__input_value"
          type="number"
          :min="catalog.cooldown_min_sec"
          :max="86400"
          step="60"
          :value="draft.cooldown_sec"
          @change="clampCooldown(($event.target as HTMLInputElement).value)"
        >
        <span class="custom-alert-editor__hint">сек. на монету</span>
      </span>
    </div>

    <div class="custom-alert-editor__row">
      <span class="custom-alert-editor__label">
        Звук уведомления
        <UiTermTooltip
          text="Свой звук для этого правила. Если не выбран — играет общий звук алертов из раздела «Уведомления»."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </span>
      <span class="custom-alert-editor__sound">
        <SoundPicker
          :model-value="draft.sound_id || NONE_SOUND_ID"
          @update:model-value="onSoundChange"
        />
      </span>
    </div>

    <label class="custom-alert-editor__row custom-alert-editor__row_inline">
      <span class="custom-alert-editor__label custom-alert-editor__label_inline">
        Напоминать, пока условие выполняется
        <UiTermTooltip
          text="По умолчанию уведомление приходит один раз — в момент, когда условие начало выполняться. С этой галкой оно будет повторяться с заданной паузой, пока условие держится. Полезно для состояний вроде высокой волатильности, бесполезно для коротких всплесков."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </span>
      <input
        v-model="draft.repeat_while_active"
        type="checkbox"
      >
    </label>

    <label class="custom-alert-editor__row custom-alert-editor__row_inline">
      <span class="custom-alert-editor__label custom-alert-editor__label_inline">
        Отправлять уведомление в Telegram
        <UiTermTooltip
          text="Нужен настроенный бот: TELEGRAM_BOT_TOKEN и TELEGRAM_CHAT_ID в файле .env. Без него сообщения отправлять некуда, уведомление придёт только на сайте."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </span>
      <input
        type="checkbox"
        :checked="draft.telegram_enabled"
        @change="onTelegramToggle"
      >
    </label>

    <label
      v-if="draft.telegram_enabled"
      class="custom-alert-editor__row custom-alert-editor__row_inline"
    >
      <span class="custom-alert-editor__label custom-alert-editor__label_inline">Показывать график в сообщении бота</span>
      <input
        v-model="draft.tg_chart_enabled"
        data-testid="custom-alert-tg-chart-enabled"
        type="checkbox"
      >
    </label>

    <div
      v-if="draft.telegram_enabled && draft.tg_chart_enabled"
      class="custom-alert-editor__row"
    >
      <span class="custom-alert-editor__label">Таймфрейм графика</span>
      <AppSettingsTgChartInterval
        v-model="draft.tg_chart_interval"
        test-id="custom-alert-tg-chart-interval"
      />
    </div>

      <div
        v-if="draft.telegram_enabled && !telegramLinked"
        class="custom-alert-editor__warning"
      >
        Telegram-бот не настроен — сообщения отправлять некуда. Подсказка в настройках, раздел «Telegram»,
        иначе уведомление придёт только на сайте.
      </div>
    </section>

    <section class="custom-alert-editor__section">
      <div class="custom-alert-editor__group-title">
        Открывать монету в терминале
        <UiTermTooltip
          text="Когда правило сработает, монета откроется в терминале сама. Терминал должен быть запущен на этом же компьютере, а вкладка Warden — открыта. Пауза между открытиями общая для всех комбо-алертов и задаётся в списке правил."
          placement="bottom-start"
        >
          <span
            class="custom-alert-editor__help"
            aria-label="Что это значит"
          >?</span>
        </UiTermTooltip>
      </div>

      <label class="custom-alert-editor__row custom-alert-editor__row_inline">
        <span class="custom-alert-editor__label custom-alert-editor__label_inline">TigerTrade</span>
        <input
          v-model="draft.open_tigertrade"
          type="checkbox"
        >
      </label>

      <div
        v-if="draft.open_tigertrade"
        class="custom-alert-editor__row"
      >
        <span class="custom-alert-editor__label">
          Группа линковки
          <UiTermTooltip
            text="Такая же группа, как в окне графика или стакана TigerTrade. Разные правила можно развести по разным окнам терминала."
            placement="bottom-start"
          >
            <span
              class="custom-alert-editor__help"
              aria-label="Что это значит"
            >?</span>
          </UiTermTooltip>
        </span>
        <span class="custom-alert-editor__control">
          <LinkGroupPicker v-model="draft.tigertrade_link_group" />
        </span>
      </div>

      <label class="custom-alert-editor__row custom-alert-editor__row_inline">
        <span class="custom-alert-editor__label custom-alert-editor__label_inline">Vataga</span>
        <input
          v-model="draft.open_vataga"
          type="checkbox"
        >
      </label>
    </section>

    <div class="custom-alert-editor__actions">
      <button
        type="button"
        class="custom-alert-editor__button custom-alert-editor__button_primary"
        :disabled="saving || validationError !== null"
        @click="onSave"
      >{{ saving ? 'Сохранение…' : 'Сохранить' }}</button>
      <button
        type="button"
        class="custom-alert-editor__button"
        @click="emit('cancel')"
      >Отмена</button>
      <span
        v-if="validationError || error"
        class="custom-alert-editor__error"
      >{{ validationError ?? error }}</span>
    </div>
  </div>
</template>

<style lang="scss">
.custom-alert-editor {
  display: flex;
  flex-direction: column;
  gap: 14px;

  &__section {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding-bottom: 14px;
    border-bottom: 1px solid var(--app-border);

    &:last-of-type {
      padding-bottom: 0;
      border-bottom: none;
    }
  }

  &__group-title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--app-muted);
    margin-top: 6px;
  }

  &__help {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 14px;
    height: 14px;
    border: 1px solid var(--app-border);
    border-radius: 50%;
    color: var(--app-muted);
    font-size: 10px;
    line-height: 1;
    cursor: help;
    flex: 0 0 auto;
    text-transform: none;
    letter-spacing: 0;

    &:hover {
      color: var(--app-text);
      border-color: var(--app-muted);
    }
  }

  &__row {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
  }

  &__row_inline {
    flex-direction: row;
    align-items: center;
    gap: 8px;
    padding: 5px 8px;
    margin: 0 -8px;
    border-radius: var(--app-radius-sm);
    cursor: pointer;
    transition: background 0.1s ease;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  &__control {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }

  &__label {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--app-muted);
    line-height: 1.3;
  }

  &__input {
    background: var(--app-surface-strong);
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    color: var(--app-text);
    padding: 6px 8px;
    font-size: 13px;
    min-width: 0;
    width: 100%;

    &_value {
      width: 100%;
      flex: 0 0 auto;
      text-align: right;
    }

    &_name {
      max-width: 420px;
    }

    &[type='number'] {
      appearance: textfield;
      -moz-appearance: textfield;

      &::-webkit-outer-spin-button,
      &::-webkit-inner-spin-button {
        -webkit-appearance: none;
        appearance: none;
        margin: 0;
      }
    }
  }

  &__select {
    --ui-term-select-height: auto;
    --ui-term-select-padding: 6px 8px;
    --ui-term-select-bg: var(--app-surface-strong);
    --ui-term-select-border-color: var(--grid-separator-color);
    --ui-term-select-font-size: 13px;
    width: 100%;
    min-width: 0;
  }

  &__conditions {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  &__condition {
    display: grid;
    grid-template-columns: minmax(0, 200px) minmax(0, 90px) minmax(0, 152px) minmax(0, 84px) 60px minmax(0, 166px) auto;
    align-items: center;
    gap: 6px;
    padding: 8px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--app-surface), #000 6%);
  }

  &__window-na {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 30px;
    font-size: 12px;
    color: var(--app-muted);
  }

  &__condition-tail {
    display: inline-flex;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
    min-width: 0;
  }

  &__hint {
    font-size: 12px;
    color: var(--app-muted);
    flex: 0 0 auto;
    white-space: nowrap;
  }

  &__suffix {
    font-size: 12px;
    color: var(--app-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  &__vol-control {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    height: 28px;
    width: 100%;
    padding: 0 8px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--app-surface), #000 8%);
    overflow: hidden;
    box-sizing: border-box;
  }

  &__vol-bar {
    position: absolute;
    inset: 0 auto 0 0;
    background: var(--app-accent);
  }

  &__vol-value {
    position: relative;
    z-index: 1;
    font-size: 12px;
    color: var(--app-text);
    pointer-events: none;
    user-select: none;
    white-space: nowrap;
  }

  &__vol-range {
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

  &__remove {
    background: none;
    border: none;
    color: var(--app-muted);
    cursor: pointer;
    font-size: 18px;
    line-height: 1;
    padding: 0 4px;

    &:hover {
      color: var(--app-danger);
    }

    &_hidden {
      visibility: hidden;
      pointer-events: none;
    }
  }

  &__condition-actions {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  &__add {
    background: none;
    border: none;
    color: var(--app-accent);
    cursor: pointer;
    font-size: 13px;
    padding: 0;

    &:disabled {
      opacity: 0.4;
      cursor: default;
    }
  }

  &__logic {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--app-muted);
    white-space: nowrap;
  }


  &__error {
    font-size: 12px;
    color: var(--app-danger);
  }

  &__warning {
    font-size: 12px;
    line-height: 1.4;
    color: var(--app-accent);
  }

  &__sound {
    display: flex;
    width: 300px;
  }

  &__label_inline {
    order: 2;
    font-size: 13px;
    color: var(--app-text);
  }

  &__logic-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  &__actions {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  &__button {
    background: var(--app-surface-strong);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    color: var(--app-text);
    padding: 7px 14px;
    font-size: 13px;
    cursor: pointer;

    &:disabled {
      opacity: 0.5;
      cursor: default;
    }

    &_primary {
      background: var(--app-accent);
      border-color: var(--app-accent);
      color: #fff;
    }
  }
}

.app-page_mobile .custom-alert-editor__condition {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  grid-template-areas:
    'metric metric tail'
    'window op op'
    'direction direction direction'
    'value suffix suffix';

  &.custom-alert-editor__condition_no-direction {
    grid-template-areas:
      'metric metric tail'
      'window op op'
      'value suffix suffix';
  }

  &.custom-alert-editor__condition_now {
    grid-template-columns: auto minmax(0, 1fr) minmax(0, 1fr) auto;
    grid-template-areas:
      'metric metric metric tail'
      'window op op op'
      'direction direction direction direction'
      'value value suffix suffix';
  }

  &.custom-alert-editor__condition_now.custom-alert-editor__condition_no-direction {
    grid-template-areas:
      'metric metric metric tail'
      'window op op op'
      'value value suffix suffix';
  }

  & > :nth-child(1) {
    grid-area: metric;
  }

  & > :nth-child(2) {
    grid-area: window;
  }

  & > :nth-child(3) {
    grid-area: op;
  }

  & > :nth-child(4) {
    grid-area: value;
  }

  & > :nth-child(5) {
    grid-area: suffix;
  }

  & > :nth-child(6) {
    grid-area: direction;
  }

  & > :nth-child(7) {
    grid-area: tail;
  }

  & > .ui-term-tooltip {
    justify-content: flex-start;
  }

  & .custom-alert-editor__window-na {
    padding: 0 8px;
  }

  & .custom-alert-editor__window-na:empty {
    display: none;
  }
}

.app-page_mobile .custom-alert-editor__condition-actions {
  flex-direction: column;
  align-items: flex-start;
}

.app-page_mobile .custom-alert-editor__add {
  white-space: nowrap;
}
</style>
