import { ref } from 'vue'
import { syncedReactive } from '@/shared/settings'

export type HotkeyAction = 'horizontal_level' | 'trend_line' | 'alert' | 'open_vataga' | 'open_tigertrade' | 'refresh_grid'

export interface HotkeyBinding {
  code: string
  altKey: boolean
  ctrlKey: boolean
  shiftKey: boolean
  metaKey: boolean
}

export const HOTKEY_ACTIONS: HotkeyAction[] = [
  'horizontal_level',
  'trend_line',
  'alert',
  'open_vataga',
  'open_tigertrade',
  'refresh_grid',
]

export const HOTKEY_LABELS: Record<HotkeyAction, string> = {
  horizontal_level: 'Горизонтальный уровень',
  trend_line: 'Трендовая линия',
  alert: 'Ценовой алерт',
  open_vataga: 'Открыть в Vataga',
  open_tigertrade: 'Открыть в TigerTrade',
  refresh_grid: 'Обновление сетки графиков',
}

const STORAGE_KEY = 'hotkeys_v2'

const DEFAULT_BINDINGS: Record<HotkeyAction, HotkeyBinding> = {
  horizontal_level: { code: 'KeyH', altKey: false, ctrlKey: false, shiftKey: true, metaKey: false },
  trend_line: { code: 'KeyT', altKey: false, ctrlKey: false, shiftKey: true, metaKey: false },
  alert: { code: 'KeyA', altKey: false, ctrlKey: false, shiftKey: true, metaKey: false },
  open_vataga: { code: 'KeyV', altKey: false, ctrlKey: false, shiftKey: true, metaKey: false },
  open_tigertrade: { code: 'KeyG', altKey: false, ctrlKey: false, shiftKey: true, metaKey: false },
  refresh_grid: { code: 'KeyR', altKey: false, ctrlKey: false, shiftKey: true, metaKey: false },
}

const parseStored = (raw: unknown): Record<HotkeyAction, HotkeyBinding> => {
  try {
    if (!raw || typeof raw !== 'object') return structuredClone(DEFAULT_BINDINGS)
    const parsed = raw as Partial<Record<HotkeyAction, HotkeyBinding>>
    const result = structuredClone(DEFAULT_BINDINGS)
    for (const action of HOTKEY_ACTIONS) {
      const binding = parsed[action]
      if (binding && typeof binding.code === 'string') {
        result[action] = binding
      }
    }
    return result
  } catch {
    return structuredClone(DEFAULT_BINDINGS)
  }
}

const codeToLabel = (code: string): string => {
  if (code.startsWith('Key')) return code.slice(3)
  if (code.startsWith('Digit')) return code.slice(5)
  const map: Record<string, string> = {
    Space: 'Space',
    Minus: '-',
    Equal: '=',
    BracketLeft: '[',
    BracketRight: ']',
    Backslash: '\\',
    Semicolon: ';',
    Quote: "'",
    Backquote: '`',
    Comma: ',',
    Period: '.',
    Slash: '/',
  }
  return map[code] ?? code
}

export const formatBinding = (binding: HotkeyBinding): string => {
  const parts: string[] = []
  if (binding.ctrlKey) parts.push('Ctrl')
  if (binding.altKey) parts.push('Alt')
  if (binding.shiftKey) parts.push('Shift')
  if (binding.metaKey) parts.push('⌘')
  parts.push(codeToLabel(binding.code))
  return parts.join(' + ')
}

export const bindingFromEvent = (event: KeyboardEvent): HotkeyBinding | null => {
  if (['Control', 'Alt', 'Shift', 'Meta'].includes(event.key)) return null
  if (!event.altKey && !event.shiftKey && !event.ctrlKey && !event.metaKey) return null
  return {
    code: event.code,
    altKey: event.altKey,
    ctrlKey: event.ctrlKey,
    shiftKey: event.shiftKey,
    metaKey: event.metaKey,
  }
}

const bindings = syncedReactive<Record<HotkeyAction, HotkeyBinding>>({ name: 'hotkeys', legacyKey: STORAGE_KEY, parse: parseStored })
const activeChartKey = ref<string | null>(null)

export const useHotkeys = () => {
  const updateBinding = (action: HotkeyAction, binding: HotkeyBinding): void => {
    bindings[action] = binding
  }

  const resetToDefaults = (): void => {
    for (const action of HOTKEY_ACTIONS) {
      bindings[action] = structuredClone(DEFAULT_BINDINGS[action])
    }
  }

  const matchEvent = (event: KeyboardEvent): HotkeyAction | null => {
    for (const action of HOTKEY_ACTIONS) {
      const b = bindings[action]
      if (
        b.code === event.code &&
        b.altKey === event.altKey &&
        b.ctrlKey === event.ctrlKey &&
        b.shiftKey === event.shiftKey &&
        b.metaKey === event.metaKey
      ) {
        return action
      }
    }
    return null
  }

  const setActiveChart = (key: string | null): void => {
    activeChartKey.value = key
  }

  return {
    bindings,
    activeChartKey,
    updateBinding,
    resetToDefaults,
    matchEvent,
    setActiveChart,
  }
}
