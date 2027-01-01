import { computed, inject } from 'vue'
import { UI_KIT_THEME } from './themeKey'
import type { ComponentStyleGroup } from './uiKitVars'

export const useDemoSection = (group: ComponentStyleGroup) => {
  const theme = inject(UI_KIT_THEME)
  if (!theme) throw new Error('UI_KIT_THEME is not provided')

  const values = computed<Record<string, string>>(() => theme.styles[group.key])
  const previewStyle = computed<Record<string, string>>(() => theme.styleOf(group))

  const setVar = (name: string, value: string): void => {
    theme.setStyle(group.key, name, value)
  }

  const resetVar = (name: string): void => {
    theme.resetStyle(group.key, name)
  }

  return { values, previewStyle, setVar, resetVar }
}
