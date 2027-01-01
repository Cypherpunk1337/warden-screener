import { computed, ref, watch } from 'vue'
import { useChartAppearance } from '@/shared/lib/charts/appearance'

export type AppThemeId = 'classic'

export interface AppThemeMeta {
  id: AppThemeId
  label: string
  description: string
  swatches: {
    bg: string
    surface: string
    text: string
    muted: string
  }
  chartBackground: string
  chartText: string
}

export const APP_THEMES: readonly AppThemeMeta[] = [
  {
    id: 'classic',
    label: 'Тёмная',
    description: 'Мягкий графит',
    swatches: { bg: '#101114', surface: '#16181c', text: '#c4c7cd', muted: '#8f939b' },
    chartBackground: '#16181c',
    chartText: '#9fa3aa',
  },
]

const STORAGE_KEY = 'app-theme'
const DEFAULT_THEME: AppThemeId = 'classic'

const isThemeId = (value: unknown): value is AppThemeId => APP_THEMES.some((theme) => theme.id === value)

const read = (): AppThemeId => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    return isThemeId(raw) ? raw : DEFAULT_THEME
  } catch {
    return DEFAULT_THEME
  }
}

const current = ref<AppThemeId>(read())

watch(current, (value) => {
  try {
    localStorage.setItem(STORAGE_KEY, value)
  } catch {
    return
  }
})

const metaOf = (id: AppThemeId): AppThemeMeta => APP_THEMES.find((theme) => theme.id === id) ?? APP_THEMES[0]!

const currentMeta = computed<AppThemeMeta>(() => metaOf(current.value))

const LEGACY_CHART_BACKGROUNDS: readonly string[] = ['#141920', '#131416', '#19191c', '#10151c', '#0f0f11', '#141416', '#131722', '#171512', '#1a1a1f', '#242426', '#17130e', '#211711', '#0b1222', '#0d1612', '#fbfcfd', '#fcfaf6']

const syncChartBackground = (next: AppThemeMeta): void => {
  const { appearance } = useChartAppearance()
  const current = appearance.backgroundColor.toLowerCase()
  const isThemeBackground = LEGACY_CHART_BACKGROUNDS.includes(current)
    || APP_THEMES.some((theme) => theme.chartBackground.toLowerCase() === current)
  if (isThemeBackground) appearance.backgroundColor = next.chartBackground
}

export const themeOverlay = (alpha: number): string => `rgba(255, 255, 255, ${alpha})`

syncChartBackground(currentMeta.value)

export const applyAppThemeToDocument = (id: AppThemeId): void => {
  if (typeof document === 'undefined') return
  document.documentElement.dataset.appTheme = id
}

export const clearAppThemeFromDocument = (): void => {
  if (typeof document === 'undefined') return
  delete document.documentElement.dataset.appTheme
}

export const useAppTheme = () => ({
  theme: current,
  themeMeta: currentMeta,
})
