<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import { UiTermTooltip } from '@/shared/ui/terminal'

interface Props {
  modelValue: string[]
  searchIndex: SearchableSymbolGroup[]
  title: string
  tooltip?: string
  placeholder?: string
  removeAriaPrefix?: string
  matchMode?: 'symbol' | 'base_asset'
}

const props = withDefaults(defineProps<Props>(), {
  tooltip: '',
  placeholder: 'Добавить монету',
  removeAriaPrefix: 'Убрать',
  matchMode: 'symbol',
})

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()

const query = ref('')
const isOpen = ref(false)
const inputRef = ref<HTMLInputElement | null>(null)
let blurTimer: ReturnType<typeof setTimeout> | null = null

const draftSet = computed<ReadonlySet<string>>(() => new Set(props.modelValue))

const symbolToBaseAsset = computed<Map<string, string>>(() => {
  const map = new Map<string, string>()
  for (const group of props.searchIndex) {
    for (const market of group.markets) {
      map.set(market.symbol.toUpperCase(), group.baseAsset)
    }
  }
  return map
})

const displayName = (value: string): string => {
  const upper = value.toUpperCase()
  if (props.matchMode === 'base_asset') return upper
  return symbolToBaseAsset.value.get(upper) ?? upper
}

const allValues = computed<string[]>(() => {
  const set = new Set<string>()
  if (props.matchMode === 'base_asset') {
    for (const group of props.searchIndex) {
      const base = group.baseAsset.toUpperCase()
      if (base) set.add(base)
    }
  } else {
    for (const group of props.searchIndex) {
      for (const market of group.markets) {
        set.add(market.symbol.toUpperCase())
      }
    }
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

const filteredValues = computed<string[]>(() => {
  const q = query.value.trim().toUpperCase()
  const filtered: string[] = []
  for (const value of allValues.value) {
    if (draftSet.value.has(value)) continue
    if (q && !value.includes(q)) continue
    filtered.push(value)
    if (filtered.length >= 50) break
  }
  return filtered
})

const exactMatch = computed<string | null>(() => {
  const q = query.value.trim().toUpperCase()
  if (!q) return null
  if (draftSet.value.has(q)) return null
  return allValues.value.includes(q) ? q : null
})

const onFocus = (): void => {
  if (blurTimer) {
    clearTimeout(blurTimer)
    blurTimer = null
  }
  isOpen.value = true
}

const onBlur = (): void => {
  blurTimer = setTimeout(() => {
    isOpen.value = false
    blurTimer = null
  }, 150)
}

const addToDraft = (value: string): void => {
  const upper = value.toUpperCase()
  if (draftSet.value.has(upper)) return
  emit('update:modelValue', [...props.modelValue, upper])
  query.value = ''
  void nextTick(() => {
    inputRef.value?.focus()
  })
}

const removeFromDraft = (value: string): void => {
  if (!draftSet.value.has(value)) return
  emit('update:modelValue', props.modelValue.filter((s) => s !== value))
}

const onEnter = (): void => {
  if (exactMatch.value) {
    addToDraft(exactMatch.value)
    return
  }
  const first = filteredValues.value[0]
  if (first) addToDraft(first)
}
</script>

<template>
  <div class="symbol-list-picker">
    <div
      v-if="props.title"
      class="symbol-list-picker__title"
    >
      <span>{{ props.title }}</span>
      <UiTermTooltip
        v-if="props.tooltip"
        :text="props.tooltip"
        placement="bottom-start"
      >
        <span
          class="symbol-list-picker__hint"
          aria-label="Подсказка"
        >?</span>
      </UiTermTooltip>
    </div>

    <div class="symbol-list-picker__input-wrapper">
      <input
        ref="inputRef"
        v-model="query"
        type="text"
        class="symbol-list-picker__input"
        :placeholder="props.placeholder"
        autocomplete="off"
        spellcheck="false"
        @focus="onFocus"
        @blur="onBlur"
        @keydown.enter.prevent="onEnter"
      >
      <div
        v-if="isOpen && filteredValues.length > 0"
        class="symbol-list-picker__dropdown custom-scrollbar"
      >
        <button
          v-for="value in filteredValues"
          :key="value"
          type="button"
          class="symbol-list-picker__option"
          :title="value"
          @mousedown.prevent="addToDraft(value)"
        >
          {{ displayName(value) }}
        </button>
      </div>
    </div>

    <div
      v-if="props.modelValue.length > 0"
      class="symbol-list-picker__chips"
    >
      <span
        v-for="value in props.modelValue"
        :key="value"
        class="symbol-list-picker__chip"
        :title="value"
      >
        <span class="symbol-list-picker__chip-text">{{ displayName(value) }}</span>
        <button
          type="button"
          class="symbol-list-picker__chip-remove"
          :aria-label="`${props.removeAriaPrefix} ${displayName(value)}`"
          @click="removeFromDraft(value)"
        >
          ✕
        </button>
      </span>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.symbol-list-picker {
  display: flex;
  flex-direction: column;
  gap: 8px;

  &__title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--app-muted);
  }

  &__hint {
    width: 14px;
    height: 14px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--grid-separator-color);
    border-radius: 50%;
    background: transparent;
    color: var(--app-muted);
    font-size: 10px;
    line-height: 1;
    cursor: help;
  }

  &__input-wrapper {
    position: relative;
    width: 100%;
  }

  &__input {
    width: 100%;
    height: 28px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    padding: 0 8px;
    box-sizing: border-box;
    outline: none;
    font-size: 12px;

    &::placeholder {
      color: var(--app-muted);
    }

    &:focus {
      border-color: var(--app-accent);
    }
  }

  &__dropdown {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    right: 0;
    z-index: 30;
    max-height: 220px;
    overflow-y: auto;
    background: var(--app-surface-solid);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    box-shadow: 0 8px 24px rgb(0 0 0 / 45%);
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  &__option {
    padding: 6px 10px;
    border: none;
    border-radius: 0;
    background: transparent;
    color: var(--app-text);
    font-size: 13px;
    text-align: left;
    cursor: pointer;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 6%);
    }
  }

  &__chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  &__chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    padding: 0 8px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    font-size: 12px;
    line-height: 1;
  }

  &__chip-text {
    font-variant-numeric: tabular-nums;
  }

  &__chip-remove {
    width: 14px;
    height: 14px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    font-size: 11px;
    line-height: 1;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 2px;

    &:hover {
      color: var(--app-text);
      background: color-mix(in srgb, var(--app-text), transparent 85%);
    }
  }
}
</style>
