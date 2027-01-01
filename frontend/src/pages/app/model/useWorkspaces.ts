import { ref, computed } from 'vue'

const STORAGE_KEY = 'workspaces:v1'
const ACTIVE_STORAGE_KEY = 'workspaces:active:v1'

export const WORKSPACE_GRID_COLUMNS = 48

export type WidgetType = 'placeholder' | 'chart' | 'symbol_list' | 'twap_all' | 'twap_symbol' | 'densities' | 'trades_tape' | 'event_feed' | 'order_book' | 'funding'

export interface WidgetInstance {
  id: string
  type: WidgetType
  x: number
  y: number
  w: number
  h: number
  config: Record<string, unknown>
  linkedTo: string | null
}

export interface WorkspaceSettings {
  showNotifications: boolean
}

export interface Workspace {
  id: string
  name: string
  order: number
  layout: WidgetInstance[]
  settings: WorkspaceSettings
  isDefault?: boolean
}

export const isDefaultWorkspace = (workspace: Workspace): boolean =>
  workspace.isDefault === true || (workspace.order === 0 && workspace.name === 'Default')

const defaultSettings = (): WorkspaceSettings => ({ showNotifications: true })

const normalizeSettings = (raw: unknown): WorkspaceSettings => {
  const source = raw as Partial<WorkspaceSettings> | undefined
  return {
    showNotifications: source?.showNotifications === true,
  }
}

export const newId = (): string => {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID()
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

const readAll = (): Workspace[] => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return (parsed as Workspace[])
      .map((w) => ({ ...w, settings: normalizeSettings(w.settings) }))
      .sort((a, b) => a.order - b.order)
  } catch {
    return []
  }
}

const writeAll = (list: Workspace[]): void => {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(list))
  } catch {}
}

const readActiveId = (): string | null => {
  try {
    return localStorage.getItem(ACTIVE_STORAGE_KEY)
  } catch {
    return null
  }
}

const writeActiveId = (id: string | null): void => {
  try {
    if (id === null) localStorage.removeItem(ACTIVE_STORAGE_KEY)
    else localStorage.setItem(ACTIVE_STORAGE_KEY, id)
  } catch {}
}

const makeDefault = (): Workspace => ({
  id: newId(),
  name: 'Default',
  order: 0,
  layout: [],
  settings: defaultSettings(),
  isDefault: true,
})

let sharedState: ReturnType<typeof createState> | null = null

const createState = () => {
  const initial = readAll()
  const seed = initial.length > 0 ? initial : [makeDefault()]
  if (initial.length === 0) writeAll(seed)

  const workspaces = ref<Workspace[]>(seed)
  const storedActive = readActiveId()
  const activeId = ref<string | null>(
    storedActive && seed.some((w) => w.id === storedActive) ? storedActive : seed[0].id
  )
  if (activeId.value !== storedActive) writeActiveId(activeId.value)

  const active = computed<Workspace | null>(() => {
    const id = activeId.value
    if (!id) return null
    return workspaces.value.find((w) => w.id === id) ?? null
  })

  const select = (id: string): void => {
    if (!workspaces.value.some((w) => w.id === id)) return
    activeId.value = id
    writeActiveId(id)
  }

  const create = (name: string, layout: WidgetInstance[] = []): void => {
    const trimmed = name.trim() || 'Новое пространство'
    const maxOrder = workspaces.value.reduce((m, w) => Math.max(m, w.order), -1)
    const next: Workspace = {
      id: newId(),
      name: trimmed,
      order: maxOrder + 1,
      layout,
      settings: defaultSettings(),
    }
    workspaces.value = [...workspaces.value, next]
    writeAll(workspaces.value)
    select(next.id)
  }

  const rename = (id: string, name: string): void => {
    const trimmed = name.trim()
    if (!trimmed) return
    workspaces.value = workspaces.value.map((w) => (w.id === id ? { ...w, name: trimmed } : w))
    writeAll(workspaces.value)
  }

  const remove = (id: string): void => {
    workspaces.value = workspaces.value.filter((w) => w.id !== id)
    if (workspaces.value.length === 0) {
      workspaces.value = [makeDefault()]
    }
    writeAll(workspaces.value)
    if (activeId.value === id) {
      activeId.value = workspaces.value[0].id
      writeActiveId(activeId.value)
    }
  }

  const updateLayout = (id: string, layout: WidgetInstance[]): void => {
    workspaces.value = workspaces.value.map((w) => (w.id === id ? { ...w, layout } : w))
    writeAll(workspaces.value)
  }

  const updateSettings = (id: string, patch: Partial<WorkspaceSettings>): void => {
    workspaces.value = workspaces.value.map((w) =>
      w.id === id ? { ...w, settings: { ...w.settings, ...patch } } : w
    )
    writeAll(workspaces.value)
  }

  return {
    workspaces,
    activeId,
    active,
    select,
    create,
    rename,
    remove,
    updateLayout,
    updateSettings,
  }
}

export const useWorkspaces = () => {
  if (!sharedState) {
    sharedState = createState()
  }
  return sharedState
}
