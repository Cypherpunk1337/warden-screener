<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import UiTermPopover from '../../popover/ui/UiTermPopover.vue'
import UiTermMenuItem from '../../menu-item/ui/UiTermMenuItem.vue'
import UiTermTextInput from '../../text-input/ui/UiTermTextInput.vue'

interface CoinGroup {
  baseAsset: string
}

const props = withDefaults(defineProps<{
  modelValue: string
  searchIndex?: readonly CoinGroup[]
  search?: (query: string) => string[]
  placeholder?: string
  allLabel?: string
  emptyLabel?: string
  menuWidth?: string
  limit?: number
}>(), {
  searchIndex: () => [],
  search: undefined,
  placeholder: 'Поиск по монете',
  allLabel: '',
  emptyLabel: 'Ничего не найдено',
  menuWidth: '240px',
  limit: 50,
})

defineOptions({ inheritAttrs: false })

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const QWERTY_MAP: Record<string, string> = {
  'й': 'q', 'ц': 'w', 'у': 'e', 'к': 'r', 'е': 't', 'н': 'y', 'г': 'u', 'ш': 'i', 'щ': 'o', 'з': 'p',
  'ф': 'a', 'ы': 's', 'в': 'd', 'а': 'f', 'п': 'g', 'р': 'h', 'о': 'j', 'л': 'k', 'д': 'l',
  'я': 'z', 'ч': 'x', 'с': 'c', 'м': 'v', 'и': 'b', 'т': 'n', 'ь': 'm',
  'Й': 'Q', 'Ц': 'W', 'У': 'E', 'К': 'R', 'Е': 'T', 'Н': 'Y', 'Г': 'U', 'Ш': 'I', 'Щ': 'O', 'З': 'P',
  'Ф': 'A', 'Ы': 'S', 'В': 'D', 'А': 'F', 'П': 'G', 'Р': 'H', 'О': 'J', 'Л': 'K', 'Д': 'L',
  'Я': 'Z', 'Ч': 'X', 'С': 'C', 'М': 'V', 'И': 'B', 'Т': 'N', 'Ь': 'M',
}

const toQwerty = (value: string): string =>
  value.split('').map((char) => QWERTY_MAP[char] ?? char).join('')

const triggerRef = ref<HTMLElement | null>(null)
const inputRef = ref<{ focus: () => void } | null>(null)
const isOpen = ref(false)
const pos = ref({ top: 0, left: 0, width: 0 })
const query = ref('')

const options = computed<string[]>(() => {
  const search = query.value.trim().toUpperCase()
  if (search.length === 0) return []
  if (props.search) return props.search(query.value).slice(0, props.limit)
  const seen = new Set<string>()
  const found: { baseAsset: string; matchIndex: number }[] = []
  for (const group of props.searchIndex) {
    const index = group.baseAsset.indexOf(search)
    if (index < 0 || seen.has(group.baseAsset)) continue
    seen.add(group.baseAsset)
    found.push({ baseAsset: group.baseAsset, matchIndex: index })
  }
  found.sort((left, right) => (
    left.matchIndex !== right.matchIndex
      ? left.matchIndex - right.matchIndex
      : left.baseAsset.localeCompare(right.baseAsset)
  ))
  return found.slice(0, props.limit).map((item) => item.baseAsset)
})

const triggerRect = (): DOMRect | null => {
  const element = triggerRef.value
  if (!element) return null
  const rect = element.getBoundingClientRect()
  if (rect.width > 0 || rect.height > 0) return rect
  const child = element.firstElementChild
  return child ? child.getBoundingClientRect() : rect
}

const open = (): void => {
  const rect = triggerRect()
  if (!rect) return
  pos.value = { top: rect.bottom + 4, left: rect.left, width: rect.width }
  query.value = ''
  isOpen.value = true
  void nextTick(() => inputRef.value?.focus())
}

const close = (): void => {
  isOpen.value = false
}

const select = (baseAsset: string): void => {
  emit('update:modelValue', baseAsset)
  close()
}

defineSlots<{
  trigger?: (props: { open: () => void; isOpen: boolean }) => unknown
  option?: (props: { baseAsset: string; select: (value: string) => void }) => unknown
}>()

const onQueryInput = (value: string): void => {
  query.value = toQwerty(value).toUpperCase()
}

const onWindowScroll = (): void => {
  if (isOpen.value) close()
}

onMounted(() => {
  window.addEventListener('scroll', onWindowScroll, true)
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onWindowScroll, true)
})

defineExpose({ open, close })
</script>

<template>
  <span
    ref="triggerRef"
    v-bind="$attrs"
    class="ui-term-coin-select"
    @mousedown.stop
  >
    <slot
      name="trigger"
      :open="open"
      :is-open="isOpen"
    />
  </span>

  <UiTermPopover
    :open="isOpen"
    :top="pos.top"
    :left="pos.left"
    :min-width="menuWidth"
    :width="menuWidth"
    :padded="false"
    max-height="320px"
    @close="close"
  >
    <div
      class="ui-term-coin-select__search"
      @mousedown.stop
    >
      <UiTermTextInput
        ref="inputRef"
        :model-value="query"
        :placeholder="placeholder"
        @update:model-value="onQueryInput"
      />
    </div>
    <div class="ui-term-coin-select__list">
      <UiTermMenuItem
        v-if="allLabel"
        :active="modelValue === ''"
        @click="select('')"
      >
        {{ allLabel }}
      </UiTermMenuItem>
      <div
        v-if="query.trim() && options.length === 0"
        class="ui-term-coin-select__empty"
      >
        {{ emptyLabel }}
      </div>
      <template
        v-for="baseAsset in options"
        :key="baseAsset"
      >
        <slot
          name="option"
          :base-asset="baseAsset"
          :select="select"
        >
          <UiTermMenuItem
            :active="baseAsset === modelValue"
            @click="select(baseAsset)"
          >
            {{ baseAsset }}
          </UiTermMenuItem>
        </slot>
      </template>
    </div>
  </UiTermPopover>
</template>

<style scoped lang="scss">
.ui-term-coin-select {
  display: contents;
}

.ui-term-coin-select__search {
  padding: 8px;
  border-bottom: 1px solid var(--app-border);
}

.ui-term-coin-select__list {
  display: flex;
  flex-direction: column;
}

.ui-term-coin-select__empty {
  padding: 14px;
  text-align: center;
  color: var(--app-muted);
  font-size: 12px;
}
</style>
