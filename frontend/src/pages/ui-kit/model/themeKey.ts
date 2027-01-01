import type { InjectionKey } from 'vue'
import type { useUiKitTheme } from './useUiKitTheme'

export type UiKitTheme = ReturnType<typeof useUiKitTheme>

export const UI_KIT_THEME: InjectionKey<UiKitTheme> = Symbol('uiKitTheme')
