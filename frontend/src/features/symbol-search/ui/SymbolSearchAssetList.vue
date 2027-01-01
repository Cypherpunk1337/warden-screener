<script setup lang="ts">
import { computed } from 'vue'
import { WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import type { SymbolSearchAsset, SymbolSearchSection } from '../model/useSymbolSearch'

const props = defineProps<{
  sections: SymbolSearchSection[]
  activeIndex: number
  assetWatchGroup: (asset: SymbolSearchAsset) => WatchlistGroup | null
}>()

const emit = defineEmits<{
  'select': [index: number]
  'open': [index: number]
}>()

interface AssetRow {
  asset: SymbolSearchAsset
  index: number
}

const rows = computed<Array<{ section: SymbolSearchSection; items: AssetRow[] }>>(() => {
  let index = 0
  return props.sections.map((section) => {
    const items = section.assets.map((asset) => ({ asset, index: index++ }))
    return { section, items }
  })
})

const watchColor = (asset: SymbolSearchAsset): string | null => {
  const group = props.assetWatchGroup(asset)
  return group === null ? null : WATCHLIST_GROUP_COLORS[group]
}

const nameParts = (asset: SymbolSearchAsset): { before: string; match: string; after: string } => {
  if (asset.matchStart < 0 || asset.matchLength === 0) {
    return { before: asset.baseAsset, match: '', after: '' }
  }
  const end = asset.matchStart + asset.matchLength
  return {
    before: asset.baseAsset.slice(0, asset.matchStart),
    match: asset.baseAsset.slice(asset.matchStart, end),
    after: asset.baseAsset.slice(end),
  }
}
</script>

<template>
  <div class="symbol-search-assets custom-scrollbar">
    <template
      v-for="row in rows"
      :key="row.section.id"
    >
      <div
        v-if="row.section.label"
        class="symbol-search-assets__label"
      >
        {{ row.section.label }}
      </div>
      <button
        v-for="item in row.items"
        :key="`${row.section.id}:${item.asset.baseAsset}`"
        type="button"
        class="symbol-search-assets__item"
        :class="{ 'symbol-search-assets__item_active': item.index === activeIndex }"
        :data-asset-index="item.index"
        @click="emit('select', item.index)"
        @dblclick="emit('open', item.index)"
      >
        <span
          v-if="watchColor(item.asset)"
          class="symbol-search-assets__dot"
          :style="{ background: watchColor(item.asset) ?? 'transparent' }"
        />
        <span class="symbol-search-assets__name">{{ nameParts(item.asset).before
        }}<mark
          v-if="nameParts(item.asset).match"
          class="symbol-search-assets__match"
        >{{ nameParts(item.asset).match }}</mark>{{ nameParts(item.asset).after }}</span>
        <span class="symbol-search-assets__count">{{ item.asset.markets.length }}</span>
      </button>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.symbol-search-assets {
  overflow-y: auto;
  overflow-x: hidden;
  padding: 6px 0 10px;
  border-right: 1px solid var(--app-border);
  min-height: 0;
}

.symbol-search-assets__label {
  padding: 8px 12px 4px;
  font-size: 10px;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  color: var(--app-muted);
}

.symbol-search-assets__item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border: 0;
  border-left: 2px solid transparent;
  background: transparent;
  color: var(--app-text);
  font-family: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;

  &:hover {
    background: rgb(var(--app-overlay-rgb) / 3%);
  }

  &_active {
    background: rgb(245 158 11 / 9%);
    border-left-color: var(--app-accent);
  }
}

.symbol-search-assets__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex: 0 0 auto;
}

.symbol-search-assets__name {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  letter-spacing: 0.02em;
}

.symbol-search-assets__match {
  background: rgb(245 158 11 / 22%);
  color: var(--app-accent-strong);
  border-radius: var(--app-radius-sm);
}

.symbol-search-assets__count {
  flex: 0 0 auto;
  font-size: 11px;
  color: var(--app-muted);
  font-variant-numeric: tabular-nums;
}
</style>
