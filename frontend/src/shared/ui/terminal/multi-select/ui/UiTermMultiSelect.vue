<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import UiTermMenuItem from '../../menu-item/ui/UiTermMenuItem.vue'
import UiTermPopover from '../../popover/ui/UiTermPopover.vue'

export interface UiTermMultiSelectOption {
  value: string
  label: string
  icon?: string
}

const props = withDefaults(defineProps<{
  modelValue: readonly string[]
  options: readonly UiTermMultiSelectOption[]
  placeholder?: string
  maxHeight?: string
  disabled?: boolean
  minSelected?: number
}>(), {
  placeholder: 'Выбрать',
  maxHeight: '320px',
  disabled: false,
  minSelected: 0,
})

defineOptions({ inheritAttrs: false })

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()

const triggerRef = ref<HTMLElement | null>(null)
const isOpen = ref<boolean>(false)
const pos = ref<{ top: number; left: number; width: number }>({ top: 0, left: 0, width: 0 })

const selected = computed<UiTermMultiSelectOption[]>(() =>
  props.options.filter((option) => props.modelValue.includes(option.value)))

const place = (): void => {
  if (!triggerRef.value) return
  const rect = triggerRef.value.getBoundingClientRect()
  pos.value = { top: rect.bottom + 4, left: rect.left, width: rect.width }
}

const open = (): void => {
  if (props.disabled) return
  place()
  isOpen.value = true
}

watch(() => props.modelValue.length, () => {
  if (isOpen.value) void nextTick(place)
})

const canRemove = computed<boolean>(() => props.modelValue.length > props.minSelected)

const toggle = (value: string): void => {
  if (props.modelValue.includes(value) && !canRemove.value) return
  const next = props.modelValue.includes(value)
    ? props.modelValue.filter((item) => item !== value)
    : [...props.modelValue, value]
  emit('update:modelValue', props.options.map((option) => option.value).filter((item) => next.includes(item)))
}

const remove = (value: string): void => {
  if (!canRemove.value) return
  emit('update:modelValue', props.modelValue.filter((item) => item !== value))
}
</script>

<template>
  <div
    ref="triggerRef"
    v-bind="$attrs"
    class="ui-term-multi-select"
    :class="{ 'ui-term-multi-select_open': isOpen, 'ui-term-multi-select_disabled': disabled }"
    role="button"
    :tabindex="disabled ? -1 : 0"
    :aria-expanded="isOpen"
    aria-haspopup="listbox"
    @click="open"
    @keydown.enter.prevent="open"
    @keydown.space.prevent="open"
  >
    <div class="ui-term-multi-select__chips">
      <span
        v-if="selected.length === 0"
        class="ui-term-multi-select__placeholder"
      >{{ placeholder }}</span>
      <span
        v-for="option in selected"
        :key="option.value"
        class="ui-term-multi-select__chip"
      >
        <img
          v-if="option.icon"
          :src="option.icon"
          alt=""
          class="ui-term-multi-select__icon"
        >
        <span>{{ option.label }}</span>
        <button
          v-if="canRemove"
          type="button"
          class="ui-term-multi-select__remove"
          :aria-label="`Убрать ${option.label}`"
          :disabled="disabled"
          @click.stop="remove(option.value)"
        >
          ×
        </button>
      </span>
    </div>
    <svg
      class="ui-term-multi-select__chevron"
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
    >
      <path
        d="M6 9l6 6 6-6"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
  </div>

  <UiTermPopover
    :open="isOpen"
    :top="pos.top"
    :left="pos.left"
    :width="`${pos.width}px`"
    :min-width="`${pos.width}px`"
    :max-height="maxHeight"
    :padded="false"
    @close="isOpen = false"
  >
    <UiTermMenuItem
      v-for="option in options"
      :key="option.value"
      :active="modelValue.includes(option.value)"
      role="option"
      :aria-selected="modelValue.includes(option.value)"
      @click="toggle(option.value)"
    >
      <span
        class="ui-term-multi-select__check"
        :class="{ 'ui-term-multi-select__check_on': modelValue.includes(option.value) }"
        aria-hidden="true"
      >✓</span>
      <img
        v-if="option.icon"
        :src="option.icon"
        alt=""
        class="ui-term-multi-select__icon"
      >
      <span class="ui-term-multi-select__option-label">{{ option.label }}</span>
    </UiTermMenuItem>
  </UiTermPopover>
</template>

<style scoped lang="scss">
.ui-term-multi-select {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  min-height: var(--ui-term-multi-select-min-height, 32px);
  padding: var(--ui-term-multi-select-padding, 3px 6px 3px 4px);
  border: 1px solid var(--ui-term-multi-select-border-color, var(--app-border));
  border-radius: var(--ui-term-multi-select-radius, var(--app-radius-sm));
  background: var(--ui-term-multi-select-bg, var(--app-surface));
  color: var(--app-text);
  font-size: var(--ui-term-multi-select-font-size, 12px);
  cursor: pointer;

  &:hover:not(.ui-term-multi-select_disabled) {
    background: var(--ui-term-multi-select-bg-hover, var(--app-surface-strong));
  }

  &:focus-visible {
    outline: none;
    border-color: var(--app-accent);
  }
}

.ui-term-multi-select_open {
  border-color: var(--app-accent);
}

.ui-term-multi-select_disabled {
  opacity: 0.5;
  cursor: default;
}

.ui-term-multi-select__chips {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
}

.ui-term-multi-select__placeholder {
  padding: 0 4px;
  color: var(--app-muted);
  line-height: 24px;
}

.ui-term-multi-select__chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 4px 0 8px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-surface-strong);
  color: var(--app-text);
  font-size: 12px;
  white-space: nowrap;
}

.ui-term-multi-select__icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

.ui-term-multi-select__remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border: none;
  border-radius: 2px;
  background: transparent;
  color: var(--app-muted);
  font-size: 13px;
  line-height: 1;
  cursor: pointer;

  &:hover:not(:disabled) {
    background: color-mix(in srgb, var(--app-text), transparent 85%);
    color: var(--app-text);
  }
}

.ui-term-multi-select__check {
  width: 12px;
  flex-shrink: 0;
  color: var(--app-accent);
  font-size: 12px;
  visibility: hidden;
}

.ui-term-multi-select__check_on {
  visibility: visible;
}

.ui-term-multi-select__option-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-term-multi-select__chevron {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  color: var(--app-muted);
  transition: transform 0.12s ease;
}

.ui-term-multi-select_open .ui-term-multi-select__chevron {
  transform: rotate(180deg);
}
</style>
