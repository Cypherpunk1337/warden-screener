<script setup lang="ts">
import { computed, inject, onMounted, ref } from 'vue'
import type { CustomAlert, CustomAlertPayload, CustomAlertPreset } from '@/shared/api/types'
import { useCustomAlertOpenSettings } from '@/shared/composables/useCustomAlertOpenSettings'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import { DEFAULT_CUSTOM_ALERT_SOUND_ID, useCustomAlerts } from '../model/useCustomAlerts'
import { TigerTradeLinkGroupKey } from '../model/useGlobalChartSettings'
import AppCustomAlertEditor from './AppCustomAlertEditor.vue'

const props = defineProps<{
  searchIndex: SearchableSymbolGroup[]
  telegramLinked: boolean
}>()

const {
  catalog,
  alerts,
  loading,
  saving,
  error,
  load,
  create,
  update,
  remove,
  toggleEnabled,
  fromPreset,
} = useCustomAlerts()

const { settings: openSettings } = useCustomAlertOpenSettings()
const globalLinkGroup = inject(TigerTradeLinkGroupKey, ref(''))

const hasAutoOpen = computed(() => alerts.value.some((a) => a.open_tigertrade || a.open_vataga))

const editing = ref<CustomAlert | null>(null)
const draft = ref<CustomAlertPayload | null>(null)

const maxConditions = computed(() => catalog.value.conditions_limit)

onMounted(() => {
  void load()
})

const emptyDraft = (): CustomAlertPayload => ({
  name: '',
  markets: catalog.value.markets.map((m) => m.market),
  base_assets: [],
  excluded_base_assets: [],
  logic: 'all',
  conditions: catalog.value.metrics.length > 0 && catalog.value.windows.length > 0
    ? [{
        metric: catalog.value.metrics[0].metric,
        window: catalog.value.windows[0].window,
        op: catalog.value.metrics[0].ops[0] ?? 'gt',
        value: catalog.value.metrics[0].ops[0] === 'ratio_gt' ? 5 : 1,
        direction: 'any',
      }]
    : [],
  min_volume24h_usd: 0,
  cooldown_sec: Math.max(catalog.value.cooldown_min_sec, 300),
  telegram_enabled: false,
  tg_chart_enabled: false,
  tg_chart_interval: '1m',
  sound_id: DEFAULT_CUSTOM_ALERT_SOUND_ID,
  repeat_while_active: false,
  open_tigertrade: false,
  open_vataga: false,
  tigertrade_link_group: globalLinkGroup.value,
  enabled: true,
})

const startCreate = (): void => {
  editing.value = null
  draft.value = emptyDraft()
}

const startPreset = (preset: CustomAlertPreset): void => {
  editing.value = null
  draft.value = { ...fromPreset(preset), tigertrade_link_group: globalLinkGroup.value }
}

const startEdit = (alert: CustomAlert): void => {
  editing.value = alert
  draft.value = {
    name: alert.name,
    markets: alert.markets,
    base_assets: alert.base_assets,
    excluded_base_assets: alert.excluded_base_assets,
    logic: alert.logic,
    conditions: alert.conditions,
    min_volume24h_usd: alert.min_volume24h_usd,
    cooldown_sec: alert.cooldown_sec,
    telegram_enabled: alert.telegram_enabled,
    tg_chart_enabled: alert.tg_chart_enabled,
    tg_chart_interval: alert.tg_chart_interval,
    sound_id: alert.sound_id,
    repeat_while_active: alert.repeat_while_active,
    open_tigertrade: alert.open_tigertrade,
    open_vataga: alert.open_vataga,
    tigertrade_link_group: alert.tigertrade_link_group || globalLinkGroup.value,
    enabled: alert.enabled,
  }
}

const cancelEdit = (): void => {
  editing.value = null
  draft.value = null
}

const onSave = async (payload: CustomAlertPayload): Promise<void> => {
  const ok = editing.value
    ? await update(editing.value.id, payload)
    : await create(payload)
  if (ok) cancelEdit()
}

const onOpenCooldownChange = (value: string): void => {
  openSettings.openCooldownSec = Math.max(0, Math.floor(Number(value) || 0))
}

const describeCondition = (metric: string, window: string, op: string, value: number): string => {
  const spec = catalog.value.metrics.find((m) => m.metric === metric)
  const metricLabel = spec?.label ?? metric
  const opLabel = spec?.op_labels?.[op] ?? catalog.value.ops[op] ?? op
  if (catalog.value.symbol_level_metrics.includes(metric)) {
    return `${metricLabel} ${opLabel} ${value}`
  }
  const windowLabel = catalog.value.windows.find((w) => w.window === window)?.label ?? window
  if (op === 'ratio_gt') return `${metricLabel} за ${windowLabel} выше обычного в ${value} раз`
  return `${metricLabel} за ${windowLabel} ${opLabel} ${value}`
}

const marketLabels = (markets: string[]): string =>
  markets
    .map((m) => catalog.value.markets.find((spec) => spec.market === m)?.label ?? m)
    .join(', ')
</script>

<template>
  <div class="custom-alerts">
    <div
      v-if="draft !== null"
      class="custom-alerts__header"
    >
      <button
        type="button"
        class="custom-alerts__back"
        aria-label="Назад к списку алертов"
        @click="cancelEdit"
      >
        <svg
          viewBox="0 0 16 16"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M10 3 L5 8 L10 13" />
        </svg>
      </button>
      <span class="custom-alerts__header-title">{{ editing ? 'Изменение алерта' : 'Новый алерт' }}</span>
    </div>

    <div
      v-else
      class="custom-alerts__intro"
    >
      Свои условия по объёму, сделкам и движению цены. Уведомление приходит на сайте,
      а при желании — в Telegram.
    </div>

    <div
      v-if="loading"
      class="custom-alerts__state"
    >Загрузка…</div>

    <template v-else>
      <div
        v-if="draft === null"
        class="custom-alerts__list"
      >
        <div
          v-for="alert in alerts"
          :key="alert.id"
          class="custom-alerts__item"
          :class="{ 'custom-alerts__item_disabled': !alert.enabled }"
        >
          <div class="custom-alerts__item-main">
            <span class="custom-alerts__item-name">{{ alert.name }}</span>
            <span
              v-for="(condition, index) in alert.conditions"
              :key="index"
              class="custom-alerts__item-condition"
            >{{ describeCondition(condition.metric, condition.window, condition.op, condition.value) }}</span>
            <span class="custom-alerts__item-scope">
              {{ marketLabels(alert.markets) }}
              · {{ alert.base_assets.length > 0 ? alert.base_assets.join(', ') : 'все монеты' }}
              <template v-if="alert.excluded_base_assets.length > 0">
                · кроме {{ alert.excluded_base_assets.join(', ') }}
              </template>
            </span>
          </div>
          <div class="custom-alerts__item-actions">
            <button
              type="button"
              class="custom-alerts__link"
              @click="toggleEnabled(alert)"
            >{{ alert.enabled ? 'Выключить' : 'Включить' }}</button>
            <button
              type="button"
              class="custom-alerts__link"
              @click="startEdit(alert)"
            >Изменить</button>
            <button
              type="button"
              class="custom-alerts__link custom-alerts__link_danger"
              @click="remove(alert.id)"
            >Удалить</button>
          </div>
        </div>

        <div
          v-if="alerts.length === 0"
          class="custom-alerts__state"
        >Пока нет ни одного алерта</div>

        <label
          v-if="hasAutoOpen"
          class="custom-alerts__open-delay"
        >
          <span class="custom-alerts__open-delay-label">
            Пауза между автооткрытиями в терминале, сек
          </span>
          <input
            class="custom-alerts__open-delay-input"
            type="number"
            min="0"
            step="1"
            :value="openSettings.openCooldownSec"
            @change="onOpenCooldownChange(($event.target as HTMLInputElement).value)"
          >
        </label>

        <div class="custom-alerts__footer">
          <button
            type="button"
            class="custom-alerts__create"
            @click="startCreate"
          >+ Создать алерт</button>
          <span class="custom-alerts__counter">{{ alerts.length }}</span>
        </div>

        <div
          v-if="catalog.presets.length > 0"
          class="custom-alerts__presets"
        >
          <div class="custom-alerts__presets-title">Готовые шаблоны</div>
          <button
            v-for="preset in catalog.presets"
            :key="preset.key"
            type="button"
            class="custom-alerts__preset"
            @click="startPreset(preset)"
          >
            <span class="custom-alerts__preset-name">{{ preset.name }}</span>
            <span class="custom-alerts__preset-description">{{ preset.description }}</span>
          </button>
        </div>
      </div>

      <AppCustomAlertEditor
        v-else
        :catalog="catalog"
        :initial="draft"
        :max-conditions="maxConditions"
        :telegram-linked="props.telegramLinked"
        :search-index="props.searchIndex"
        :saving="saving"
        :error="error"
        @save="onSave"
        @cancel="cancelEdit"
      />
    </template>
  </div>
</template>

<style lang="scss">
.custom-alerts {
  display: flex;
  flex-direction: column;
  gap: 12px;

  &__intro {
    font-size: 13px;
    color: var(--app-muted);
    line-height: 1.5;
  }

  &__header {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  &__back {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    padding: 0;
    background: none;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    color: var(--app-muted);
    cursor: pointer;

    svg {
      width: 14px;
      height: 14px;
    }

    &:hover {
      color: var(--app-text);
      border-color: var(--app-muted);
    }
  }

  &__header-title {
    font-size: 13px;
    color: var(--app-text);
    font-weight: 500;
  }

  &__state {
    font-size: 13px;
    color: var(--app-muted);
    padding: 8px 0;
  }

  &__list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  &__item {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    padding: 10px 12px;
    transition: background 0.1s ease;

    &:hover {
      background: var(--app-surface-strong);
    }

    &_disabled {
      opacity: 0.5;
    }
  }

  &__item-main {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  &__item-name {
    font-size: 13px;
    color: var(--app-text);
    font-weight: 500;
  }

  &__item-condition,
  &__item-scope {
    font-size: 12px;
    color: var(--app-muted);
  }

  &__item-actions {
    display: flex;
    gap: 10px;
    flex: 0 0 auto;
  }

  &__link {
    background: none;
    border: none;
    color: var(--app-accent);
    cursor: pointer;
    font-size: 12px;
    padding: 0;

    &_danger:hover {
      color: var(--app-danger);
    }
  }

  &__open-delay {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    padding: 8px 12px;
    cursor: pointer;
    transition: background 0.1s ease;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  &__open-delay-label {
    font-size: 13px;
    color: var(--app-muted);
  }

  &__open-delay-input {
    width: 72px;
    height: 26px;
    padding: 0 8px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    font-size: 12px;
  }

  &__footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  &__create {
    background: var(--app-accent);
    border: none;
    border-radius: var(--app-radius-sm);
    color: #fff;
    cursor: pointer;
    font-size: 13px;
    padding: 7px 14px;

    &:disabled {
      opacity: 0.5;
      cursor: default;
    }
  }

  &__counter {
    font-size: 12px;
    color: var(--app-muted);
  }

  &__presets {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 8px;
  }

  &__presets-title {
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--app-muted);
  }

  &__preset {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    background: none;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    padding: 8px 12px;
    cursor: pointer;
    text-align: left;

    &:hover:not(:disabled) {
      border-color: var(--app-accent);
    }

    &:disabled {
      opacity: 0.5;
      cursor: default;
    }
  }

  &__preset-name {
    font-size: 13px;
    color: var(--app-text);
  }

  &__preset-description {
    font-size: 12px;
    color: var(--app-muted);
  }
}
</style>
