<script setup lang="ts">
import { computed, ref } from 'vue'
import { WATCHLIST_GROUPS, WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import { UiTermSegmented, type UiTermSegment } from '@/shared/ui/terminal'
import { SIDEBAR_COLUMN_LABELS } from '../model/useSidebarColumns'
import {
  formatSidebarFilterValue,
  type SidebarColumnFilter,
  type SidebarFilterOp,
  type SidebarNumericColumnKey,
} from '../model/useSidebarFilters'
import SidebarFilterEditor, { type SidebarFilterDraft } from './SidebarFilterEditor.vue'

const props = defineProps<{
  filters: Partial<Record<SidebarNumericColumnKey, SidebarColumnFilter>>
  keys: readonly SidebarNumericColumnKey[]
  isWatchlistOnly: boolean
  watchlistGroup: WatchlistGroup | null
  watchlistTotalCount: number
  allCount: number
}>()

const emit = defineEmits<{
  setFilter: [key: SidebarNumericColumnKey, op: SidebarFilterOp, value: number]
  clearFilter: [key: SidebarNumericColumnKey]
  watchlistFilterSelect: [scope: WatchlistGroup | 'all' | null]
}>()

const editor = ref<{ x: number; y: number; initial: SidebarFilterDraft | null; preset: SidebarNumericColumnKey | null } | null>(null)

const activeFilters = computed(() => props.keys
  .map((key) => ({ key, filter: props.filters[key] }))
  .filter((item): item is { key: SidebarNumericColumnKey; filter: SidebarColumnFilter } => item.filter !== undefined))

const addableKeys = computed<SidebarNumericColumnKey[]>(() => props.keys.filter((key) => props.filters[key] === undefined))

const editorColumns = computed<SidebarNumericColumnKey[]>(() => {
  const current = editor.value?.initial?.key ?? editor.value?.preset ?? null
  const free = props.keys.filter((key) => key !== current && props.filters[key] === undefined)
  return current ? [current, ...free] : free
})

const anchor = (event: MouseEvent): { x: number; y: number } => {
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  return { x: rect.left, y: rect.bottom + 4 }
}

const openEditorAt = (x: number, y: number, key: SidebarNumericColumnKey | null): void => {
  const filter = key ? props.filters[key] : undefined
  editor.value = {
    x,
    y,
    initial: key && filter ? { key, op: filter.op, value: filter.value } : null,
    preset: key,
  }
}

const openEditor = (event: MouseEvent, key: SidebarNumericColumnKey | null): void => {
  const { x, y } = anchor(event)
  openEditorAt(x, y, key)
}

const closeEditor = (): void => {
  editor.value = null
}

const onApply = (draft: SidebarFilterDraft, replaces: SidebarNumericColumnKey | null): void => {
  if (replaces) emit('clearFilter', replaces)
  emit('setFilter', draft.key, draft.op, draft.value)
  closeEditor()
}

const onRemove = (key: SidebarNumericColumnKey): void => {
  emit('clearFilter', key)
  closeEditor()
}

const modeOptions = computed<UiTermSegment[]>(() => [
  { value: 'all', label: 'Все монеты', badge: props.allCount, testId: 'sidebar-mode-all' },
  { value: 'watchlist', label: '★ Избранное', badge: props.watchlistTotalCount, testId: 'sidebar-mode-watchlist' },
])

const onModeChange = (mode: string): void => {
  if (mode === 'watchlist' && !props.isWatchlistOnly) emit('watchlistFilterSelect', 'all')
  if (mode === 'all' && props.isWatchlistOnly) emit('watchlistFilterSelect', null)
}

const selectGroup = (group: WatchlistGroup | null): void => {
  emit('watchlistFilterSelect', group ?? 'all')
}

defineExpose({ openEditorAt })
</script>

<template>
  <div
    class="sidebar-filter-bar"
    data-testid="sidebar-filter-bar"
  >
    <UiTermSegmented
      class="sidebar-filter-bar__mode"
      :model-value="isWatchlistOnly ? 'watchlist' : 'all'"
      :options="modeOptions"
      variant="toggle"
      block
      @update:model-value="onModeChange"
    />
    <div
      v-if="isWatchlistOnly"
      class="sidebar-filter-bar__row"
    >
      <button
        type="button"
        class="sidebar-filter-bar__group"
        :class="{ 'sidebar-filter-bar__group_on': watchlistGroup === null }"
        @click="selectGroup(null)"
      >
        Все группы
      </button>
      <button
        v-for="group in WATCHLIST_GROUPS"
        :key="group"
        type="button"
        class="sidebar-filter-bar__group"
        :class="{ 'sidebar-filter-bar__group_on': watchlistGroup === group }"
        :style="{ '--sidebar-filter-bar-accent': WATCHLIST_GROUP_COLORS[group] }"
        :aria-label="`Группа ${group}`"
        :data-testid="`sidebar-watchlist-group-${group}`"
        @click="selectGroup(group)"
      >
        <span class="sidebar-filter-bar__group-dot" />
      </button>
    </div>
    <div
      v-else
      class="sidebar-filter-bar__row"
    >
    <span
      v-for="item in activeFilters"
      :key="item.key"
      class="sidebar-filter-bar__chip sidebar-filter-bar__chip_on"
    >
      <button
        type="button"
        class="sidebar-filter-bar__chip-body"
        :data-testid="`sidebar-filter-chip-${item.key}`"
        @click="openEditor($event, item.key)"
      >
        {{ SIDEBAR_COLUMN_LABELS[item.key] }} {{ item.filter.op === '>=' ? '≥' : '≤' }}
        <span class="sidebar-filter-bar__value">{{ formatSidebarFilterValue(item.key, item.filter.value) }}</span>
      </button>
      <button
        type="button"
        class="sidebar-filter-bar__chip-remove"
        :aria-label="`Убрать фильтр: ${SIDEBAR_COLUMN_LABELS[item.key]}`"
        @click="emit('clearFilter', item.key)"
      >
        ×
      </button>
    </span>
    <button
      v-if="addableKeys.length > 0"
      type="button"
      class="sidebar-filter-bar__add"
      data-testid="sidebar-filter-add"
      @click="openEditor($event, null)"
    >
      <svg
        class="sidebar-filter-bar__add-icon"
        viewBox="0 0 16 16"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <path d="M8 3.5v9M3.5 8h9" />
      </svg>
      Добавить фильтр
    </button>
    </div>

    <SidebarFilterEditor
      :open="editor !== null"
      :x="editor?.x ?? 0"
      :y="editor?.y ?? 0"
      :keys="editorColumns"
      :initial="editor?.initial ?? null"
      @apply="onApply"
      @remove="onRemove"
      @close="closeEditor"
    />
  </div>
</template>

<style scoped lang="scss">
.sidebar-filter-bar {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 6px 8px;
  border-bottom: 1px solid var(--app-border);
  --sidebar-filter-bar-accent: var(--app-accent);
}

.sidebar-filter-bar__mode {
  --ui-term-segmented-font-size: 12px;
}

.sidebar-filter-bar__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.sidebar-filter-bar__group {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 22px;
  min-width: 28px;
  padding: 0 8px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-md);
  background: var(--app-surface);
  color: var(--app-muted);
  font: inherit;
  font-size: 11px;
  cursor: pointer;
  transition: border-color 0.12s ease, background-color 0.12s ease, color 0.12s ease;

  &:hover {
    border-color: var(--app-muted);
    color: var(--app-text);
  }
}

.sidebar-filter-bar__group_on {
  border-color: color-mix(in srgb, var(--sidebar-filter-bar-accent), transparent 45%);
  background: color-mix(in srgb, var(--sidebar-filter-bar-accent), transparent 85%);
  color: var(--app-text);
}

.sidebar-filter-bar__group-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--sidebar-filter-bar-accent);
}

.sidebar-filter-bar__chip {
  display: inline-flex;
  align-items: center;
  height: 22px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-md);
  background: var(--app-surface);
  color: var(--app-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.sidebar-filter-bar__chip_on {
  border-color: color-mix(in srgb, var(--app-text) 28%, var(--app-surface-solid));
  background: color-mix(in srgb, var(--app-text) 9%, var(--app-surface-solid));
  color: var(--app-text);
}

.sidebar-filter-bar__chip-body {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 100%;
  padding: 0 6px 0 8px;
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.sidebar-filter-bar__value {
  color: var(--app-accent-soft-text);
}

.sidebar-filter-bar__chevron {
  width: 12px;
  height: 12px;
  color: var(--app-muted);
}

.sidebar-filter-bar__chip-remove {
  width: 18px;
  height: 100%;
  padding: 0;
  border: none;
  border-left: 1px solid color-mix(in srgb, var(--app-text) 28%, var(--app-surface-solid));
  border-radius: 0 calc(var(--app-radius-md) - 1px) calc(var(--app-radius-md) - 1px) 0;
  background: transparent;
  color: var(--app-muted);
  font-size: 13px;
  line-height: 1;
  cursor: pointer;
  transition: background-color 0.12s ease, color 0.12s ease;

  &:hover {
    background: rgb(var(--app-overlay-rgb) / 10%);
    color: var(--app-text);
  }
}

.sidebar-filter-bar__add {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 9px 0 7px;
  border: 1px solid color-mix(in srgb, var(--app-text) 28%, var(--app-surface-solid));
  border-radius: var(--app-radius-md);
  background: color-mix(in srgb, var(--app-text) 9%, var(--app-surface-solid));
  color: var(--app-text);
  font: inherit;
  font-size: 11px;
  cursor: pointer;
  transition: border-color 0.12s ease, background-color 0.12s ease;

  &:hover {
    border-color: color-mix(in srgb, var(--app-text) 45%, var(--app-surface-solid));
    background: color-mix(in srgb, var(--app-text) 14%, var(--app-surface-solid));
  }
}

.sidebar-filter-bar__add-icon {
  width: 12px;
  height: 12px;
  color: var(--app-accent-soft-text);
}
</style>
