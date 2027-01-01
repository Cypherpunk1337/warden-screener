import { computed } from 'vue'
import type { DensityMode, LegacyDensityPreferences, V2DensityPreferences } from '@/shared/api/types'
import { densitiesSettings } from '@/shared/composables/densitiesSettings'
import { useDensityMode } from '@/shared/composables/useDensityMode'
import { overrideSectionLegacy, readLegacyJson, readLegacyRaw, toJson, writeLegacyJson, type JsonObject } from '@/shared/settings'
import type { DensityNotificationSettings } from '@/shared/composables/useDensityNotificationSettings'
import { densityFavorites } from './densityFavorites'
import {
  createDefaultLegacySettings,
  parseLegacySettings,
  type DensityTier,
  type LegacyDensitySettings,
} from './legacySettings'
import {
  createDefaultSettings,
  DENSITY_MAX_DISTANCE_PERCENT,
  parseSettings,
  type DensitySettings,
} from './settings'
import { createDensityView } from './view'

const HEX_COLOR = /^#[0-9a-fA-F]{6}$/

const pickColor = (raw: string | undefined, fallback: string): string =>
  typeof raw === 'string' && HEX_COLOR.test(raw) ? raw : fallback

const pickDistance = (raw: number, fallback: number): number =>
  raw > 0 && raw <= DENSITY_MAX_DISTANCE_PERCENT ? raw : fallback

const pickTier = (multiplier: number, visible: boolean, color: string | undefined, fallback: DensityTier): DensityTier => ({
  multiplier: multiplier >= 1 ? multiplier : fallback.multiplier,
  visible,
  color: pickColor(color, fallback.color),
})

const legacyFromServer = (local: LegacyDensitySettings, remote: LegacyDensityPreferences): LegacyDensitySettings => {
  const colors = remote.colors ?? {}
  const savedByModes = Object.keys(colors).length > 0
  const minSizes = { ...local.minSizes }
  for (const [key, value] of Object.entries(remote.min_sizes ?? {})) {
    if (value > 0) minSizes[key] = value
  }
  return {
    ...local,
    selectedExchanges: [...remote.selected_exchanges],
    minSizes,
    baseTier: { visible: remote.base_tier_visible, color: pickColor(colors.base_tier, local.baseTier.color) },
    tiers: [
      pickTier(remote.tier_1_multiplier, remote.tier_1_visible, colors.tier_1, local.tiers[0]),
      pickTier(remote.tier_2_multiplier, remote.tier_2_visible, colors.tier_2, local.tiers[1]),
    ],
    symbolOverrides: (remote.overrides ?? []).map((o) => ({
      baseAsset: o.base_asset,
      minSizeSpot: o.min_size_spot,
      minSizeFutures: o.min_size_futures,
      visible: o.visible,
      exchanges: [...(o.exchanges ?? [])],
      tier1Multiplier: o.tier_1_multiplier ?? null,
      tier2Multiplier: o.tier_2_multiplier ?? null,
    })),
    minLifetimeSec: remote.min_lifetime_seconds >= 0 ? remote.min_lifetime_seconds : local.minLifetimeSec,
    distanceLimitPercent: pickDistance(remote.distance_limit_percent, local.distanceLimitPercent),
    densitiesPerSide: savedByModes && remote.densities_per_side >= 0 ? remote.densities_per_side : local.densitiesPerSide,
  }
}

const legacyToServer = (
  s: LegacyDensitySettings,
  tiers: DensityNotificationSettings,
  tgEnabled: boolean,
): LegacyDensityPreferences => ({
  tg_enabled: tgEnabled,
  base_tier_tg_enabled: tiers.base_tier,
  tier_1_tg_enabled: tiers.tier_1,
  tier_2_tg_enabled: tiers.tier_2,
  approach_tg_enabled: true,
  erosion_tg_enabled: true,
  base_tier_visible: s.baseTier.visible,
  tier_1_visible: s.tiers[0].visible,
  tier_2_visible: s.tiers[1].visible,
  tier_1_multiplier: s.tiers[0].multiplier,
  tier_2_multiplier: s.tiers[1].multiplier,
  selected_exchanges: [...s.selectedExchanges],
  min_sizes: { ...s.minSizes },
  overrides: s.symbolOverrides.map((o) => ({
    base_asset: o.baseAsset,
    visible: o.visible,
    min_size_spot: o.minSizeSpot,
    min_size_futures: o.minSizeFutures,
    exchanges: [...o.exchanges],
    tier_1_multiplier: o.tier1Multiplier,
    tier_2_multiplier: o.tier2Multiplier,
  })),
  distance_limit_percent: s.distanceLimitPercent,
  min_lifetime_seconds: s.minLifetimeSec,
  colors: { base_tier: s.baseTier.color, tier_1: s.tiers[0].color, tier_2: s.tiers[1].color },
  densities_per_side: s.densitiesPerSide,
})

const v2FromServer = (local: DensitySettings, remote: V2DensityPreferences): DensitySettings => {
  const colors = remote.colors ?? {}
  return {
    ...local,
    selectedExchanges: [...remote.selected_exchanges],
    visibleClasses: { small: remote.small_visible, medium: remote.medium_visible, large: remote.large_visible },
    classColors: {
      small: pickColor(colors.small, local.classColors.small),
      medium: pickColor(colors.medium, local.classColors.medium),
      large: pickColor(colors.large, local.classColors.large),
    },
    hiddenAssets: [...(remote.hidden_assets ?? [])],
    minSize: remote.min_size > 0 ? remote.min_size : local.minSize,
    minLifetimeSec: remote.min_lifetime_seconds > 0 ? remote.min_lifetime_seconds : local.minLifetimeSec,
    distanceLimitPercent: pickDistance(remote.distance_limit_percent, local.distanceLimitPercent),
    densitiesPerSide: remote.densities_per_side >= 0 ? remote.densities_per_side : local.densitiesPerSide,
  }
}

const v2ToServer = (
  s: DensitySettings,
  tiers: DensityNotificationSettings,
  tgEnabled: boolean,
): V2DensityPreferences => ({
  tg_enabled: tgEnabled,
  small_tg_enabled: tiers.base_tier,
  medium_tg_enabled: tiers.tier_1,
  large_tg_enabled: tiers.tier_2,
  approach_tg_enabled: true,
  erosion_tg_enabled: true,
  small_visible: s.visibleClasses.small,
  medium_visible: s.visibleClasses.medium,
  large_visible: s.visibleClasses.large,
  selected_exchanges: [...s.selectedExchanges],
  hidden_assets: [...s.hiddenAssets],
  min_size: s.minSize,
  distance_limit_percent: s.distanceLimitPercent,
  min_lifetime_seconds: s.minLifetimeSec,
  colors: { ...s.classColors },
  densities_per_side: s.densitiesPerSide,
})

const emptyTiers = (): DensityNotificationSettings => ({ base_tier: false, tier_1: false, tier_2: false })

const legacyTiers = (prefs: LegacyDensityPreferences | null): DensityNotificationSettings =>
  prefs ? { base_tier: prefs.base_tier_tg_enabled, tier_1: prefs.tier_1_tg_enabled, tier_2: prefs.tier_2_tg_enabled } : emptyTiers()

const v2Tiers = (prefs: V2DensityPreferences | null): DensityNotificationSettings =>
  prefs ? { base_tier: prefs.small_tg_enabled, tier_1: prefs.medium_tg_enabled, tier_2: prefs.large_tg_enabled } : emptyTiers()

const buildV2Settings = (): DensitySettings => {
  const base = { ...createDefaultSettings(), favorites: [...densityFavorites.v2] }
  const prefs = densitiesSettings.v2
  if (!prefs) return base
  return v2FromServer(base, prefs.selected_exchanges.length > 0 ? prefs : { ...prefs, selected_exchanges: base.selectedExchanges })
}

const buildLegacySettings = (): LegacyDensitySettings => {
  const base = { ...createDefaultLegacySettings(), favorites: [...densityFavorites.legacy] }
  const prefs = densitiesSettings.legacy
  if (!prefs) return base
  return legacyFromServer(base, prefs.selected_exchanges.length > 0 ? prefs : { ...prefs, selected_exchanges: base.selectedExchanges })
}

const LEGACY_MODE_KEY = 'density-mode'
const LEGACY_V2_KEY = 'density-settings'
const LEGACY_LEGACY_KEY = 'density-settings-legacy'

const writeRawKey = (key: string, value: string): void => {
  try {
    localStorage.setItem(key, value)
  } catch {
    return
  }
}

overrideSectionLegacy(
  'densities',
  () => {
    const mode = readLegacyRaw(LEGACY_MODE_KEY)
    const v2Raw = readLegacyJson(LEGACY_V2_KEY)
    const legacyRaw = readLegacyJson(LEGACY_LEGACY_KEY)
    if (mode === null && v2Raw === undefined && legacyRaw === undefined) return undefined
    const out: JsonObject = { mode: mode === 'v2' ? 'v2' : 'legacy' }
    if (legacyRaw !== undefined) out.legacy = toJson(legacyToServer(parseLegacySettings(legacyRaw), emptyTiers(), false))
    if (v2Raw !== undefined) out.v2 = toJson(v2ToServer(parseSettings(v2Raw), emptyTiers(), false))
    return out
  },
  () => {
    writeLegacyJson(LEGACY_V2_KEY, toJson(buildV2Settings()))
    writeLegacyJson(LEGACY_LEGACY_KEY, toJson(buildLegacySettings()))
    writeRawKey(LEGACY_MODE_KEY, densitiesSettings.mode)
  },
)

export const useDensityPreferences = () => {
  const { densityMode, setDensityMode } = useDensityMode()
  const settings = computed<DensitySettings>(buildV2Settings)
  const legacySettings = computed<LegacyDensitySettings>(buildLegacySettings)
  const tiers = computed<Record<DensityMode, DensityNotificationSettings>>(() => ({
    legacy: legacyTiers(densitiesSettings.legacy),
    v2: v2Tiers(densitiesSettings.v2),
  }))
  const tgEnabled = computed<Record<DensityMode, boolean>>(() => ({
    legacy: densitiesSettings.legacy?.tg_enabled ?? false,
    v2: densitiesSettings.v2?.tg_enabled ?? false,
  }))

  const view = computed(() => createDensityView(densityMode.value, settings.value, legacySettings.value))
  const activeTiers = computed<DensityNotificationSettings>(() => tiers.value[densityMode.value])
  const activeTgEnabled = computed<boolean>(() => tgEnabled.value[densityMode.value])

  const writeV2 = (next: DensitySettings, nextTiers: DensityNotificationSettings, nextTgEnabled: boolean): void => {
    densitiesSettings.v2 = v2ToServer(next, nextTiers, nextTgEnabled)
  }

  const writeLegacy = (next: LegacyDensitySettings, nextTiers: DensityNotificationSettings, nextTgEnabled: boolean): void => {
    densitiesSettings.legacy = legacyToServer(next, nextTiers, nextTgEnabled)
  }

  const updateSettings = (next: DensitySettings): void => {
    densityFavorites.v2 = [...next.favorites]
    writeV2(next, tiers.value.v2, tgEnabled.value.v2)
  }

  const updateLegacySettings = (next: LegacyDensitySettings): void => {
    densityFavorites.legacy = [...next.favorites]
    writeLegacy(next, tiers.value.legacy, tgEnabled.value.legacy)
  }

  const stageNotifications = (next: DensityNotificationSettings, nextTgEnabled: boolean): void => {
    if (densityMode.value === 'v2') writeV2(settings.value, { ...next }, nextTgEnabled)
    else writeLegacy(legacySettings.value, { ...next }, nextTgEnabled)
  }

  const updateNotifications = (next: DensityNotificationSettings, nextTgEnabled: boolean): void => {
    stageNotifications(next, nextTgEnabled)
  }

  const switchMode = (mode: DensityMode): void => {
    if (mode === densityMode.value) return
    setDensityMode(mode)
  }

  return {
    mode: densityMode,
    settings,
    legacySettings,
    view,
    activeTiers,
    activeTgEnabled,
    updateSettings,
    updateLegacySettings,
    stageNotifications,
    updateNotifications,
    switchMode,
  }
}
