<script setup lang="ts">
import { computed, inject, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { apiClient } from '@/shared/api'
import type { DensityFilter, DensityMode } from '@/shared/api/types'
import { useRealtimeDensities } from '@/shared/composables/useRealtimeDensities'
import { ALL_DENSITY_EXCHANGE_KEYS } from '../model/density/exchanges'
import { DEFAULT_MIN_SIZE, type LegacyDensitySettings, type SymbolOverride } from '../model/density/legacySettings'
import { createOrderbookBuilder, type DensityLegacyCardContext, type OrderbookCardsResult } from '../model/density/orderbook'
import type { DensitySettings } from '../model/density/settings'
import { createDensityView } from '../model/density/view'
import { DensityWorkspaceContextKey } from '../model/density/workspaceContext'
import DensityOrderbook from './DensityOrderbook.vue'

const props = defineProps<{
  mode: DensityMode
  settings: DensitySettings
  legacySettings: LegacyDensitySettings
}>()

interface OpenPayload {
  baseAsset: string
  sourceExchange: string
  sourceMarketType: string
  sourceSymbol: string
}

const emit = defineEmits<{
  'update:settings': [settings: DensitySettings]
  'update:legacySettings': [settings: LegacyDensitySettings]
  'open-chart': [payload: OpenPayload]
  'open-tigertrade': [payload: OpenPayload]
  'open-vataga': [payload: OpenPayload]
}>()

const REBUILD_THROTTLE_MS = 250

const isLoading = ref(false)
const apiError = ref<string | null>(null)

const ctx = inject(DensityWorkspaceContextKey, null)

const view = computed(() => createDensityView(props.mode, props.settings, props.legacySettings))

const serverBaseSizes = computed<Map<string, number>>(() => ctx?.serverBaseSizes.value ?? new Map())
const serverDefaultBaseSize = computed<number>(() => ctx?.serverDefaultBaseSize.value ?? 0)

const legacyCard = computed<DensityLegacyCardContext | null>(() => {
  if (props.mode !== 'legacy') return null
  const settings = props.legacySettings
  return {
    overrides: settings.symbolOverrides,
    selectedExchanges: settings.selectedExchanges,
    globalMinSizes: settings.minSizes,
    globalTier1Multiplier: settings.tiers[0].multiplier,
    globalTier2Multiplier: settings.tiers[1].multiplier,
    serverBaseSizes: serverBaseSizes.value,
    serverDefaultBaseSize: serverDefaultBaseSize.value,
  }
})

const {
  error: wsError,
  onDelta,
  onFlush,
  replaceFromApi,
  subscribe,
  unsubscribe,
} = useRealtimeDensities({ autoConnect: true })

const orderbookResult = shallowRef<OrderbookCardsResult>({ cards: [], rawCount: 0 })
const orderbookBuilder = createOrderbookBuilder()

const offDelta = onDelta((delta) => {
  if (delta.reset) {
    orderbookBuilder.reset(delta.items)
    return
  }
  for (const key of delta.deleted) orderbookBuilder.dropKey(key)
  for (const item of delta.upserted) orderbookBuilder.upsert(item)
})

const buildFilters = (): DensityFilter[] => {
  const allNeeded = new Set(view.value.subscribedExchanges)
  if (allNeeded.size === ALL_DENSITY_EXCHANGE_KEYS.length) return []
  return Array.from(allNeeded).map((key) => {
    const [exchange, market_type] = key.split(':')
    return { exchange: exchange!, market_type: market_type! }
  })
}

let rebuildThrottle: ReturnType<typeof setTimeout> | null = null

const rebuildOrderbook = (): void => {
  if (rebuildThrottle) {
    clearTimeout(rebuildThrottle)
    rebuildThrottle = null
  }
  const current = view.value
  if (current.subscribedExchanges.length === 0) {
    orderbookResult.value = { cards: [], rawCount: 0 }
    return
  }
  orderbookResult.value = orderbookBuilder.build({
    view: current,
    favorites: new Set(current.favorites),
    nowSec: Date.now() / 1000,
  })
}

const scheduleRebuild = (): void => {
  if (rebuildThrottle) return
  rebuildThrottle = setTimeout(() => {
    rebuildThrottle = null
    rebuildOrderbook()
  }, REBUILD_THROTTLE_MS)
}

const offFlush = onFlush(scheduleRebuild)

const LIFETIME_RECHECK_MS = 5000

const lifetimeTimer = setInterval(() => {
  if (view.value.minLifetimeSec <= 0) return
  orderbookBuilder.invalidate()
  scheduleRebuild()
}, LIFETIME_RECHECK_MS)

watch(view, () => {
  orderbookBuilder.invalidate()
  rebuildOrderbook()
})

watch(
  () => [props.mode, [...view.value.subscribedExchanges].sort().join(','), view.value.distanceLimitPercent, JSON.stringify(view.value.serverFilter)],
  () => {
    void refreshData()
  },
)

const loadDensities = async (): Promise<void> => {
  isLoading.value = true
  apiError.value = null

  try {
    const filters = buildFilters()
    const items = await apiClient.getActiveDensities(props.mode, { filters, maxDistancePercent: view.value.distanceLimitPercent })
    replaceFromApi(items)
    rebuildOrderbook()
  } catch (err: unknown) {
    apiError.value = err instanceof Error ? err.message : 'Не удалось загрузить плотности'
  } finally {
    isLoading.value = false
  }
}

const resubscribe = (): void => {
  const filters = buildFilters()
  subscribe({
    ...(filters.length > 0 ? { filters } : {}),
    maxDistance: view.value.distanceLimitPercent,
    mode: props.mode,
    densityFilter: view.value.serverFilter,
  })
}

const refreshData = async (): Promise<void> => {
  resubscribe()
  await loadDensities()
}

const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value))

const toggleFavoriteIn = (favorites: string[], baseAsset: string): void => {
  const idx = favorites.indexOf(baseAsset)
  if (idx >= 0) favorites.splice(idx, 1)
  else favorites.push(baseAsset)
}

const updateLegacy = (mutate: (draft: LegacyDensitySettings) => void): void => {
  const draft = clone(props.legacySettings)
  mutate(draft)
  emit('update:legacySettings', draft)
}

const updateV2 = (mutate: (draft: DensitySettings) => void): void => {
  const draft = clone(props.settings)
  mutate(draft)
  emit('update:settings', draft)
}

const handleToggleFavorite = (baseAsset: string): void => {
  if (props.mode === 'legacy') updateLegacy((draft) => toggleFavoriteIn(draft.favorites, baseAsset))
  else updateV2((draft) => toggleFavoriteIn(draft.favorites, baseAsset))
}

const getServerBaseSize = (baseAsset: string): number =>
  serverBaseSizes.value.get(baseAsset) ?? (serverDefaultBaseSize.value || DEFAULT_MIN_SIZE)

const handleHideAsset = (baseAsset: string): void => {
  if (props.mode === 'v2') {
    updateV2((draft) => {
      if (!draft.hiddenAssets.includes(baseAsset)) draft.hiddenAssets.push(baseAsset)
    })
    return
  }
  updateLegacy((draft) => {
    const existing = draft.symbolOverrides.find((o) => o.baseAsset === baseAsset)
    if (existing) {
      existing.visible = false
      return
    }
    draft.symbolOverrides.push({
      baseAsset,
      minSizeSpot: getServerBaseSize(baseAsset),
      minSizeFutures: getServerBaseSize(baseAsset),
      visible: false,
      exchanges: [...draft.selectedExchanges],
      tier1Multiplier: null,
      tier2Multiplier: null,
    })
  })
}

const handleSaveOverride = (override: SymbolOverride): void => {
  updateLegacy((draft) => {
    const idx = draft.symbolOverrides.findIndex((o) => o.baseAsset === override.baseAsset)
    if (idx >= 0) draft.symbolOverrides[idx] = override
    else draft.symbolOverrides.push(override)
  })
}

const handleDeleteOverride = (baseAsset: string): void => {
  updateLegacy((draft) => {
    draft.symbolOverrides = draft.symbolOverrides.filter((o) => o.baseAsset !== baseAsset)
  })
}

onMounted(async () => {
  await refreshData()
})

onBeforeUnmount(() => {
  clearInterval(lifetimeTimer)
  if (rebuildThrottle) {
    clearTimeout(rebuildThrottle)
    rebuildThrottle = null
  }
  offFlush()
  offDelta()
  unsubscribe()
})
</script>

<template>
  <div class="app-densities">
    <p
      v-if="apiError"
      class="app-densities__error"
    >
      Ошибка API: {{ apiError }}
    </p>

    <p
      v-if="wsError"
      class="app-densities__error"
    >
      Ошибка WS: {{ wsError }}
    </p>

    <div
      v-if="isLoading"
      class="app-densities__state"
    >
      Загрузка плотностей...
    </div>

    <div
      v-else-if="!apiError && orderbookResult.rawCount === 0"
      class="app-densities__state"
    >
      Активные плотности отсутствуют.
    </div>

    <div
      v-else
      class="app-densities__board custom-scrollbar"
    >
      <DensityOrderbook
        :cards="orderbookResult.cards"
        :legacy="legacyCard"
        @hide-asset="handleHideAsset"
        @toggle-favorite="handleToggleFavorite"
        @save-override="handleSaveOverride"
        @delete-override="handleDeleteOverride"
        @open-chart="emit('open-chart', $event)"
        @open-tigertrade="emit('open-tigertrade', $event)"
        @open-vataga="emit('open-vataga', $event)"
      />
    </div>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-densities {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  & .app-densities__error {
    margin: 0;
    padding: 8px 12px;
    font-size: 0.78rem;
    color: var(--app-danger);
    background: color-mix(in srgb, var(--app-danger), transparent 90%);
  }

  & .app-densities__state {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--app-muted);
  }

  & .app-densities__board {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
}
</style>
