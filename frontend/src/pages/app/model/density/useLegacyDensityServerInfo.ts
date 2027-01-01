import { computed, ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { BaseAssetInfo } from '@/shared/api/types'

export const useLegacyDensityServerInfo = () => {
  const serverBaseSizes = ref<Map<string, number>>(new Map())
  const serverDefaultBaseSize = ref(0)
  const rawBaseAssets = ref<BaseAssetInfo[]>([])
  const ignoredBaseAssets = ref<Set<string>>(new Set())

  const baseAssets = computed<BaseAssetInfo[]>(() =>
    rawBaseAssets.value.filter((ba) => !ignoredBaseAssets.value.has(ba.base_asset.toUpperCase())))

  const load = (): void => {
    apiClient.getDensityBaseSizes().then((result) => {
      serverDefaultBaseSize.value = result.default
      const map = new Map<string, number>()
      for (const entry of result.overrides) map.set(entry.base_asset, entry.base_size)
      serverBaseSizes.value = map
      ignoredBaseAssets.value = new Set((result.ignored_base_assets ?? []).map((a) => a.toUpperCase()))
    }).catch(() => {})
    apiClient.getBaseAssets(true).then((result) => {
      rawBaseAssets.value = result
    }).catch(() => {})
  }

  return { serverBaseSizes, serverDefaultBaseSize, baseAssets, load }
}
