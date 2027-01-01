<script setup lang="ts">
import { computed } from 'vue'
import { UiTermSelect, type UiTermSelectOption } from '@/shared/ui/terminal'
import { notificationSoundAssets } from '@/shared/assets/sounds'
import { NONE_SOUND_ID, useNotificationSound } from '@/shared/composables'

const props = defineProps<{
  modelValue: string
  previewVolume?: number
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const { preview } = useNotificationSound()

const options = computed<UiTermSelectOption[]>(() => [
  { value: NONE_SOUND_ID, label: 'Без звука' },
  ...notificationSoundAssets.map((asset) => ({ value: asset.id, label: asset.label })),
])

const onSelect = (value: string): void => {
  emit('update:modelValue', value)
}

const onPreviewCurrent = (): void => {
  if (props.modelValue === NONE_SOUND_ID) return
  preview(props.modelValue, props.previewVolume)
}
</script>

<template>
  <div class="sound-picker">
    <button
      type="button"
      class="sound-picker__preview-btn"
      :disabled="props.modelValue === NONE_SOUND_ID"
      aria-label="Прослушать выбранный звук"
      @click="onPreviewCurrent"
    >
      <svg
        viewBox="0 0 20 20"
        fill="currentColor"
        aria-hidden="true"
      >
        <path
          fill-rule="evenodd"
          clip-rule="evenodd"
          d="M4.5 3.545c0-1.23 1.355-1.98 2.4-1.33l9.06 5.646a1.565 1.565 0 0 1 0 2.658l-9.06 5.647c-1.045.65-2.4-.1-2.4-1.33V3.545Z"
        />
      </svg>
    </button>

    <UiTermSelect
      class="sound-picker__select"
      :model-value="props.modelValue"
      :options="options"
      width="100%"
      match-trigger-width
      max-height="240px"
      @update:model-value="onSelect"
    />
  </div>
</template>

<style lang="scss">
.sound-picker {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-width: 0;
}

.sound-picker__preview-btn {
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  padding: 0;
  border: 1px solid var(--grid-separator-color);
  border-radius: var(--app-radius-sm);
  background: var(--app-surface);
  color: var(--app-text);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;

  &:hover:not(:disabled) {
    background: var(--app-surface-strong);
  }

  &:disabled {
    opacity: 0.4;
    cursor: default;
  }

  svg {
    width: 12px;
    height: 12px;
    display: block;
  }
}

.sound-picker__select {
  flex: 1 1 auto;
  min-width: 0;

  --ui-term-select-border-color: var(--grid-separator-color);
  --ui-term-select-padding: 0 6px 0 8px;
}
</style>
