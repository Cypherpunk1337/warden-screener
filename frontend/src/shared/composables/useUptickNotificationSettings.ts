import { reactive } from 'vue'
import { commitSectionDraft, type Json, recordDraftOrigin, syncedReactive, toJson } from '@/shared/settings'

const DEFAULT_TIGERTRADE_LINK_GROUP = '0'
const DEFAULT_OPEN_COOLDOWN_SEC = 10

export interface UptickNotificationSettings {
  openTigerTrade: boolean
  openVataga: boolean
  tigerTradeLinkGroup: string
  openCooldownSec: number
}

const UPTICK_LEGACY_KEYS = ['venues', 'ignoredAssets'] as const

export type UptickLegacyFields = Partial<Record<typeof UPTICK_LEGACY_KEYS[number], Json>>

type StoredUptickSettings = UptickNotificationSettings & UptickLegacyFields

const STORAGE_KEY = 'UptickNotificationSettings'

const createDefaults = (): UptickNotificationSettings => ({
  openTigerTrade: false,
  openVataga: false,
  tigerTradeLinkGroup: DEFAULT_TIGERTRADE_LINK_GROUP,
  openCooldownSec: DEFAULT_OPEN_COOLDOWN_SEC,
})

const clone = (src: UptickNotificationSettings): UptickNotificationSettings => ({
  openTigerTrade: src.openTigerTrade,
  openVataga: src.openVataga,
  tigerTradeLinkGroup: src.tigerTradeLinkGroup,
  openCooldownSec: src.openCooldownSec,
})

const pickLegacy = (raw: Record<string, unknown>): UptickLegacyFields => {
  const out: UptickLegacyFields = {}
  for (const key of UPTICK_LEGACY_KEYS) {
    if (key in raw) out[key] = toJson(raw[key])
  }
  return out
}

const parse = (raw: unknown): StoredUptickSettings => {
  try {
    if (!raw || typeof raw !== 'object') return createDefaults()
    const parsed = raw as Partial<UptickNotificationSettings>
    const defaults = createDefaults()
    const rawCooldown = Number(parsed.openCooldownSec)
    return {
      ...pickLegacy(raw as Record<string, unknown>),
      openTigerTrade: typeof parsed.openTigerTrade === 'boolean' ? parsed.openTigerTrade : defaults.openTigerTrade,
      openVataga: typeof parsed.openVataga === 'boolean' ? parsed.openVataga : defaults.openVataga,
      tigerTradeLinkGroup: typeof parsed.tigerTradeLinkGroup === 'string' ? parsed.tigerTradeLinkGroup : defaults.tigerTradeLinkGroup,
      openCooldownSec: Number.isFinite(rawCooldown) && rawCooldown >= 0 ? Math.floor(rawCooldown) : defaults.openCooldownSec,
    }
  } catch {
    return createDefaults()
  }
}

const state = syncedReactive<StoredUptickSettings>({ name: 'uptickNotifications', legacyKey: STORAGE_KEY, parse })

const createDraft = (): UptickNotificationSettings => recordDraftOrigin('uptickNotifications', reactive(clone(state)))

const commitDraft = (draft: UptickNotificationSettings): void => commitSectionDraft('uptickNotifications', draft, () => {
  state.openTigerTrade = draft.openTigerTrade
  state.openVataga = draft.openVataga
  state.tigerTradeLinkGroup = draft.tigerTradeLinkGroup
  state.openCooldownSec = draft.openCooldownSec
})

export const mirrorUptickLegacyFields = (fields: Required<UptickLegacyFields>): void => {
  Object.assign(state, fields)
}

export const useUptickNotificationSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
