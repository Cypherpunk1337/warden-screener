<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  UiTermButton,
  UiTermPopover,
  UiTermSegmented,
  UiTermSelect,
  UiTermSlider,
  UiTermTextInput,
  type UiTermSegment,
  type UiTermSelectOption,
} from '@/shared/ui/terminal'
import { SIDEBAR_COLUMN_LABELS } from '../model/useSidebarColumns'
import {
  SIDEBAR_FILTER_OPS,
  SIDEBAR_FILTER_RANGES,
  formatSidebarFilterInput,
  parseSidebarFilterInput,
  type SidebarFilterOp,
  type SidebarNumericColumnKey,
} from '../model/useSidebarFilters'

export interface SidebarFilterDraft {
  key: SidebarNumericColumnKey
  op: SidebarFilterOp
  value: number
}

const props = defineProps<{
  open: boolean
  x: number
  y: number
  keys: readonly SidebarNumericColumnKey[]
  initial: SidebarFilterDraft | null
}>()

const emit = defineEmits<{
  apply: [draft: SidebarFilterDraft, replaces: SidebarNumericColumnKey | null]
  remove: [key: SidebarNumericColumnKey]
  close: []
}>()

const OP_LABELS: Record<SidebarFilterOp, string> = { '>=': '≥ не меньше', '<=': '≤ не больше' }

const key = ref<SidebarNumericColumnKey>('volume')
const op = ref<SidebarFilterOp>('>=')
const value = ref(0)
const text = ref('')

const defaultValue = (column: SidebarNumericColumnKey): number => {
  const range = SIDEBAR_FILTER_RANGES[column]
  return range.indexToValue(range.valueToIndex(0))
}

const setValue = (next: number): void => {
  value.value = next
  text.value = formatSidebarFilterInput(key.value, next)
}

const reset = (): void => {
  const initial = props.initial
  key.value = initial?.key ?? props.keys[0] ?? 'volume'
  op.value = initial?.op ?? SIDEBAR_FILTER_OPS[key.value][0] ?? '>='
  setValue(initial?.value ?? defaultValue(key.value))
}

watch(() => props.open, (open) => {
  if (open) reset()
}, { immediate: true })

const columnOptions = computed<UiTermSelectOption[]>(() =>
  props.keys.map((column) => ({ value: column, label: SIDEBAR_COLUMN_LABELS[column] })))

const opOptions = computed<UiTermSegment[]>(() =>
  SIDEBAR_FILTER_OPS[key.value].map((item) => ({ value: item, label: OP_LABELS[item] })))

const range = computed(() => SIDEBAR_FILTER_RANGES[key.value])

const sliderIndex = computed<number>(() => range.value.valueToIndex(value.value))

const onColumnChange = (next: string): void => {
  const column = props.keys.find((item) => item === next)
  if (!column || column === key.value) return
  key.value = column
  op.value = SIDEBAR_FILTER_OPS[column][0] ?? '>='
  setValue(defaultValue(column))
}

const onOpChange = (next: string): void => {
  const allowed = SIDEBAR_FILTER_OPS[key.value].find((item) => item === next)
  if (allowed) op.value = allowed
}

const onSliderInput = (index: number): void => {
  setValue(range.value.indexToValue(index))
}

const onTextInput = (next: string): void => {
  text.value = next
  const parsed = parseSidebarFilterInput(key.value, next)
  if (parsed !== null) value.value = parsed
}

const onTextBlur = (): void => {
  text.value = formatSidebarFilterInput(key.value, value.value)
}

const apply = (): void => {
  const replaces = props.initial && props.initial.key !== key.value ? props.initial.key : null
  emit('apply', { key: key.value, op: op.value, value: value.value }, replaces)
}
</script>

<template>
  <UiTermPopover
    :open="open"
    :top="y"
    :left="x"
    width="264px"
    @close="emit('close')"
  >
    <div
      class="sidebar-filter-editor"
      data-testid="sidebar-filter-editor"
      @keydown.enter.prevent="apply"
    >
      <label class="sidebar-filter-editor__field">
        <span>Колонка</span>
        <UiTermSelect
          :model-value="key"
          :options="columnOptions"
          width="100%"
          @update:model-value="onColumnChange"
        />
      </label>
      <UiTermSegmented
        v-if="opOptions.length > 1"
        :model-value="op"
        :options="opOptions"
        variant="toggle"
        block
        @update:model-value="onOpChange"
      />
      <span
        v-else
        class="sidebar-filter-editor__op"
      >{{ OP_LABELS[op] }}</span>
      <UiTermTextInput
        :model-value="text"
        placeholder="Значение"
        data-testid="sidebar-filter-value"
        @update:model-value="onTextInput"
        @blur="onTextBlur"
      />
      <UiTermSlider
        :model-value="sliderIndex"
        :min="0"
        :max="range.maxIndex"
        :step="1"
        :show-value="false"
        @update:model-value="onSliderInput"
      />
      <div class="sidebar-filter-editor__actions">
        <UiTermButton
          v-if="initial"
          size="sm"
          @click="emit('remove', initial.key)"
        >
          Удалить
        </UiTermButton>
        <UiTermButton
          size="sm"
          tone="primary"
          class="sidebar-filter-editor__apply"
          @click="apply"
        >
          Применить
        </UiTermButton>
      </div>
    </div>
  </UiTermPopover>
</template>

<style scoped lang="scss">
.sidebar-filter-editor {
  display: flex;
  flex-direction: column;
  gap: 10px;
  --ui-term-select-height: 28px;
  --ui-term-text-input-height: 28px;
  --ui-term-slider-accent: var(--app-text);
}

.sidebar-filter-editor__field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: var(--app-muted);
  font-size: 11px;
}

.sidebar-filter-editor__op {
  color: var(--app-muted);
  font-size: 12px;
}

.sidebar-filter-editor__actions {
  display: flex;
  gap: 8px;
}

.sidebar-filter-editor__apply {
  --ui-term-button-color: color-mix(in srgb, var(--app-text) 18%, var(--app-surface-solid));
  --ui-term-button-text-color: var(--app-text-strong);

  margin-left: auto;
}
</style>
