import { computed } from 'vue'
import { syncedReactive } from '@/shared/settings'
import { SCALPING_COLUMNS, type ScalpingColumn, type ScalpingColumnKey } from './mock'

export const SCALPING_CHARTS_PER_COLUMN_OPTIONS = [0, 1, 2, 3, 4] as const

const DEFAULT_CHARTS_PER_COLUMN = 3
const STORAGE_KEY = 'scalping-layout-v1'

export interface ScalpingLayoutColumn {
  key: ScalpingColumnKey
  visible: boolean
}

interface ScalpingLayoutState {
  columns: ScalpingLayoutColumn[]
  chartsPerColumn: number
}

const isColumnKey = (value: unknown): value is ScalpingColumnKey =>
  SCALPING_COLUMNS.some((column) => column.key === value)

const clampCharts = (value: unknown): number => {
  const max = SCALPING_CHARTS_PER_COLUMN_OPTIONS[SCALPING_CHARTS_PER_COLUMN_OPTIONS.length - 1] ?? DEFAULT_CHARTS_PER_COLUMN
  if (typeof value !== 'number' || !Number.isFinite(value)) return DEFAULT_CHARTS_PER_COLUMN
  return Math.min(max, Math.max(0, Math.round(value)))
}

const defaultState = (): ScalpingLayoutState => ({
  columns: SCALPING_COLUMNS.map((column) => ({ key: column.key, visible: true })),
  chartsPerColumn: DEFAULT_CHARTS_PER_COLUMN,
})

const normalizeColumns = (raw: unknown): ScalpingLayoutColumn[] => {
  const result: ScalpingLayoutColumn[] = []
  if (Array.isArray(raw)) {
    for (const item of raw) {
      if (typeof item !== 'object' || item === null) continue
      const { key, visible } = item as { key?: unknown; visible?: unknown }
      if (!isColumnKey(key) || result.some((column) => column.key === key)) continue
      result.push({ key, visible: visible !== false })
    }
  }
  for (const column of SCALPING_COLUMNS) {
    if (!result.some((item) => item.key === column.key)) result.push({ key: column.key, visible: true })
  }
  return result
}

const parse = (raw: unknown): ScalpingLayoutState => {
  try {
    if (!raw || typeof raw !== 'object') return defaultState()
    const parsed = raw as { columns?: unknown; chartsPerColumn?: unknown }
    return { columns: normalizeColumns(parsed.columns), chartsPerColumn: clampCharts(parsed.chartsPerColumn) }
  } catch {
    return defaultState()
  }
}

const state = syncedReactive<ScalpingLayoutState>({ name: 'scalpingLayout', legacyKey: STORAGE_KEY, parse })

const visibleColumns = computed<ScalpingColumn[]>(() =>
  state.columns
    .filter((column) => column.visible)
    .flatMap((column) => SCALPING_COLUMNS.filter((item) => item.key === column.key)))

const columnTitle = (key: ScalpingColumnKey): string =>
  SCALPING_COLUMNS.find((column) => column.key === key)?.title ?? key

const isVisible = (key: ScalpingColumnKey): boolean =>
  state.columns.some((column) => column.key === key && column.visible)

const setVisible = (key: ScalpingColumnKey, visible: boolean): void => {
  const column = state.columns.find((item) => item.key === key)
  if (column) column.visible = visible
}

const moveColumn = (key: ScalpingColumnKey, toIndex: number): void => {
  const fromIndex = state.columns.findIndex((column) => column.key === key)
  if (fromIndex < 0) return
  const target = Math.min(Math.max(toIndex, 0), state.columns.length - 1)
  if (target === fromIndex) return
  const [moved] = state.columns.splice(fromIndex, 1)
  if (moved) state.columns.splice(target, 0, moved)
}

const setChartsPerColumn = (value: number): void => {
  state.chartsPerColumn = clampCharts(value)
}

const reset = (): void => {
  const next = defaultState()
  state.columns = next.columns
  state.chartsPerColumn = next.chartsPerColumn
}

export const useScalpingLayout = () => ({
  state,
  visibleColumns,
  columnTitle,
  isVisible,
  setVisible,
  moveColumn,
  setChartsPerColumn,
  reset,
})
