import type { InjectionKey, Ref } from 'vue'
import type {
  DensityMode,
  DensitySizeClass,
  DensitySubscriptionFilter,
  DensitySubscriptionOverride,
  DensityTierKey,
} from '@/shared/api/types'
import {
  DENSITY_CLASS_LABELS,
  DENSITY_CLASS_RANK,
  DENSITY_CLUSTER_CLASS_LABELS,
  type DensitySettings,
} from './settings'
import {
  DEFAULT_MIN_SIZE,
  LEGACY_TIER_LABELS,
  type DensityTier,
  type LegacyDensitySettings,
  type SymbolOverride,
} from './legacySettings'

export interface DensityClassifyInput {
  exchange: string
  marketType: string
  baseAsset: string
  volumeUsdt: number
  baseSize: number
  sizeClass: string | null | undefined
  isCluster: boolean
}

export interface DensityTierMatch {
  tier: DensityTierKey
  color: string
  label: string
  rank: number
  multiplier: number | null
}

export interface DensityView {
  mode: DensityMode
  subscribedExchanges: string[]
  densitiesPerSide: number
  favorites: string[]
  minLifetimeSec: number
  distanceLimitPercent: number
  classify: (input: DensityClassifyInput) => DensityTierMatch | null
  serverFilter: DensitySubscriptionFilter
  tierColor: (tier: DensityTierKey) => string
  tierLabel: (tier: DensityTierKey) => string
}

export const DENSITY_MODE_LABELS: Record<DensityMode, string> = {
  legacy: 'Ручной',
  v2: 'Ликвидность (v2 Beta)',
}

export const DENSITY_MODE_OPTIONS: ReadonlyArray<{ value: DensityMode; label: string }> = [
  { value: 'legacy', label: DENSITY_MODE_LABELS.legacy },
  { value: 'v2', label: DENSITY_MODE_LABELS.v2 },
]

export const DensityViewKey: InjectionKey<Ref<DensityView>> = Symbol('densityView')

const isSizeClass = (value: unknown): value is DensitySizeClass =>
  value === 'small' || value === 'medium' || value === 'large'

const TIER_BY_CLASS: Record<DensitySizeClass, DensityTierKey> = {
  small: 'base_tier',
  medium: 'tier_1',
  large: 'tier_2',
}

const CLASS_BY_TIER: Record<DensityTierKey, DensitySizeClass> = {
  base_tier: 'small',
  tier_1: 'medium',
  tier_2: 'large',
}

export const isInDensityMode = (
  item: { volume_usdt: number; base_size: number; size_class?: string | null; kind?: string },
  mode: DensityMode,
): boolean => {
  if (mode === 'v2') return isSizeClass(item.size_class)
  return item.kind !== 'cluster' && item.base_size > 0 && item.volume_usdt >= item.base_size
}

export const createV2DensityView = (settings: DensitySettings): DensityView => {
  const selected = new Set(settings.selectedExchanges)
  const hidden = new Set(settings.hiddenAssets)
  return {
    mode: 'v2',
    subscribedExchanges: settings.selectedExchanges,
    densitiesPerSide: settings.densitiesPerSide,
    favorites: settings.favorites,
    minLifetimeSec: settings.minLifetimeSec,
    distanceLimitPercent: settings.distanceLimitPercent,
    classify: (input) => {
      if (!isSizeClass(input.sizeClass)) return null
      if (!selected.has(`${input.exchange}:${input.marketType}`)) return null
      if (hidden.has(input.baseAsset.toUpperCase())) return null
      if (!settings.visibleClasses[input.sizeClass]) return null
      if (input.volumeUsdt < settings.minSize) return null
      return {
        tier: TIER_BY_CLASS[input.sizeClass],
        color: settings.classColors[input.sizeClass],
        label: (input.isCluster ? DENSITY_CLUSTER_CLASS_LABELS : DENSITY_CLASS_LABELS)[input.sizeClass],
        rank: DENSITY_CLASS_RANK[input.sizeClass],
        multiplier: null,
      }
    },
    serverFilter: {
      exchanges: [...settings.selectedExchanges],
      classes: (['small', 'medium', 'large'] as const).filter((sizeClass) => settings.visibleClasses[sizeClass]),
      hidden_assets: [...settings.hiddenAssets],
      default_min_size: settings.minSize,
    },
    tierColor: (tier) => settings.classColors[CLASS_BY_TIER[tier]],
    tierLabel: (tier) => DENSITY_CLASS_LABELS[CLASS_BY_TIER[tier]],
  }
}

export const legacyTierMultipliers = (override: SymbolOverride | undefined, tiers: [DensityTier, DensityTier]): [number, number] => [
  override?.tier1Multiplier && override.tier1Multiplier > 0 ? override.tier1Multiplier : tiers[0].multiplier,
  override?.tier2Multiplier && override.tier2Multiplier > 0 ? override.tier2Multiplier : tiers[1].multiplier,
]

const matchLegacyTier = (multiplier: number, override: SymbolOverride | undefined, tiers: [DensityTier, DensityTier]): DensityTierKey => {
  const [m1, m2] = legacyTierMultipliers(override, tiers)
  const ordered: Array<{ key: DensityTierKey; mult: number }> = m1 >= m2
    ? [{ key: 'tier_1', mult: m1 }, { key: 'tier_2', mult: m2 }]
    : [{ key: 'tier_2', mult: m2 }, { key: 'tier_1', mult: m1 }]
  for (const option of ordered) {
    if (multiplier >= option.mult) return option.key
  }
  return 'base_tier'
}

const toSubscriptionOverride = (override: SymbolOverride): DensitySubscriptionOverride => {
  if (!override.visible) return { base_asset: override.baseAsset, visible: false }
  return {
    base_asset: override.baseAsset,
    visible: true,
    min_size_spot: override.minSizeSpot,
    min_size_futures: override.minSizeFutures,
    exchanges: [...override.exchanges],
    ...(override.tier1Multiplier ? { tier_1_multiplier: override.tier1Multiplier } : {}),
    ...(override.tier2Multiplier ? { tier_2_multiplier: override.tier2Multiplier } : {}),
  }
}

export const createLegacyDensityView = (settings: LegacyDensitySettings): DensityView => {
  const selected = new Set(settings.selectedExchanges)
  const overrides = new Map<string, SymbolOverride>()
  for (const override of settings.symbolOverrides) overrides.set(override.baseAsset.toUpperCase(), override)
  const subscribed = new Set(settings.selectedExchanges)
  for (const override of settings.symbolOverrides) {
    if (override.visible) for (const key of override.exchanges) subscribed.add(key)
  }

  const tierColor = (tier: DensityTierKey): string =>
    tier === 'tier_1' ? settings.tiers[0].color : tier === 'tier_2' ? settings.tiers[1].color : settings.baseTier.color
  const tierVisible = (tier: DensityTierKey): boolean =>
    tier === 'tier_1' ? settings.tiers[0].visible : tier === 'tier_2' ? settings.tiers[1].visible : settings.baseTier.visible
  const tierRank = (tier: DensityTierKey, override: SymbolOverride | undefined): number => {
    if (tier === 'base_tier') return 0
    const [m1, m2] = legacyTierMultipliers(override, settings.tiers)
    return tier === 'tier_1' ? m1 : m2
  }

  return {
    mode: 'legacy',
    subscribedExchanges: Array.from(subscribed),
    densitiesPerSide: settings.densitiesPerSide,
    favorites: settings.favorites,
    minLifetimeSec: settings.minLifetimeSec,
    distanceLimitPercent: settings.distanceLimitPercent,
    classify: (input) => {
      if (input.isCluster || !(input.baseSize > 0) || input.volumeUsdt < input.baseSize) return null
      const exchangeKey = `${input.exchange}:${input.marketType}`
      const override = overrides.get(input.baseAsset.toUpperCase())
      if (override) {
        if (!override.visible || !override.exchanges.includes(exchangeKey)) return null
      } else if (!selected.has(exchangeKey)) {
        return null
      }
      const minSize = override
        ? (input.marketType === 'spot' ? override.minSizeSpot : override.minSizeFutures)
        : settings.minSizes[exchangeKey] ?? DEFAULT_MIN_SIZE
      if (input.volumeUsdt < minSize) return null
      const multiplier = input.volumeUsdt / Math.max(input.baseSize, minSize)
      const tier = matchLegacyTier(multiplier, override, settings.tiers)
      if (!tierVisible(tier)) return null
      return { tier, color: tierColor(tier), label: LEGACY_TIER_LABELS[tier], rank: tierRank(tier, override), multiplier }
    },
    serverFilter: {
      exchanges: [...settings.selectedExchanges],
      min_sizes: { ...settings.minSizes },
      default_min_size: DEFAULT_MIN_SIZE,
      tier_1_multiplier: settings.tiers[0].multiplier,
      tier_2_multiplier: settings.tiers[1].multiplier,
      base_tier_visible: settings.baseTier.visible,
      tier_1_visible: settings.tiers[0].visible,
      tier_2_visible: settings.tiers[1].visible,
      overrides: settings.symbolOverrides.map(toSubscriptionOverride),
    },
    tierColor,
    tierLabel: (tier) => LEGACY_TIER_LABELS[tier],
  }
}

export const createDensityView = (
  mode: DensityMode,
  settings: DensitySettings,
  legacySettings: LegacyDensitySettings,
): DensityView => (mode === 'legacy' ? createLegacyDensityView(legacySettings) : createV2DensityView(settings))

export const withinDensityDistance = (distancePercent: number, view: DensityView): boolean =>
  Number.isFinite(distancePercent) && Math.abs(distancePercent) <= view.distanceLimitPercent
