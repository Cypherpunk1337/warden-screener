<script setup lang="ts">
import { computed, ref } from 'vue'
import UiTermMenuItem from '../../menu-item/ui/UiTermMenuItem.vue'
import UiTermPopover from '../../popover/ui/UiTermPopover.vue'

export interface UiTermSelectOption {
  value: string
  label: string
  disabled?: boolean
}

const props = withDefaults(defineProps<{
  modelValue: string
  options: readonly UiTermSelectOption[]
  placeholder?: string
  width?: string
  menuWidth?: string
  matchTriggerWidth?: boolean
  maxHeight?: string
  dense?: boolean
  disabled?: boolean
}>(), {
  placeholder: 'Выбрать',
  width: '',
  menuWidth: '',
  matchTriggerWidth: false,
  maxHeight: '',
  dense: false,
  disabled: false,
})

defineOptions({ inheritAttrs: false })

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const triggerRef = ref<HTMLElement | null>(null)
const isOpen = ref<boolean>(false)
const pos = ref<{ top: number; left: number; width: number }>({ top: 0, left: 0, width: 0 })

const current = computed<UiTermSelectOption | undefined>(() =>
  props.options.find((option) => option.value === props.modelValue))

const label = computed<string>(() => current.value?.label ?? props.placeholder)

const open = (): void => {
  if (props.disabled || !triggerRef.value) return
  const rect = triggerRef.value.getBoundingClientRect()
  pos.value = { top: rect.bottom + 4, left: rect.left, width: rect.width }
  isOpen.value = true
}

defineExpose({
  focus: (): void => triggerRef.value?.focus(),
  open: (): void => open(),
})

const select = (option: UiTermSelectOption): void => {
  if (option.disabled) return
  emit('update:modelValue', option.value)
  isOpen.value = false
}
</script>

<template>
  <button
    ref="triggerRef"
    v-bind="$attrs"
    type="button"
    class="ui-term-select"
    :class="{ 'ui-term-select_open': isOpen, 'ui-term-select_placeholder': !current }"
    :style="props.width ? { width: props.width } : undefined"
    :disabled="disabled"
    :aria-expanded="isOpen"
    aria-haspopup="listbox"
    @click="open"
  >
    <slot
      name="value"
      :option="current"
    >
      <span class="ui-term-select__label">{{ label }}</span>
    </slot>
    <svg
      class="ui-term-select__chevron"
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
  </button>

  <UiTermPopover
    :open="isOpen"
    :top="pos.top"
    :left="pos.left"
    :width="matchTriggerWidth ? `${pos.width}px` : menuWidth"
    :min-width="menuWidth || `${pos.width}px`"
    :max-height="maxHeight"
    :dense="dense"
    :padded="false"
    @close="isOpen = false"
  >
    <UiTermMenuItem
      v-for="option in options"
      :key="option.value"
      :active="option.value === modelValue"
      :disabled="option.disabled"
      @click="select(option)"
    >
      <slot
        name="option"
        :option="option"
      ><span class="ui-term-select__option-label">{{ option.label }}</span></slot>
    </UiTermMenuItem>
  </UiTermPopover>
</template>

<style scoped lang="scss">
.ui-term-select {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-width: 0;
  height: var(--ui-term-select-height, 24px);
  padding: var(--ui-term-select-padding, 0 6px 0 8px);
  border: 1px solid var(--ui-term-select-border-color, var(--app-border));
  border-radius: var(--ui-term-select-radius, var(--app-radius-sm));
  background: var(--ui-term-select-bg, var(--app-surface));
  color: var(--ui-term-select-color, var(--app-text));
  font: inherit;
  font-size: var(--ui-term-select-font-size, 12px);
  cursor: pointer;

  &:hover:not(:disabled) {
    background: var(--ui-term-select-bg-hover, var(--app-surface-strong));
  }

  &:disabled {
    opacity: 0.5;
    cursor: default;
  }
}

.ui-term-select_open {
  border-color: var(--ui-term-select-border-focus, var(--app-accent));
}

.ui-term-select_placeholder {
  color: var(--app-muted);
}

.ui-term-select__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-term-select__option-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-term-select__chevron {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  color: var(--app-muted);
  transition: transform 0.12s ease;
}

.ui-term-select_open .ui-term-select__chevron {
  transform: rotate(180deg);
}
</style>
