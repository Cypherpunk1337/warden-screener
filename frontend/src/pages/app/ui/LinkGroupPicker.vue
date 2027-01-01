<script setup lang="ts">
import { ref } from 'vue'

const props = defineProps<{
  modelValue: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const isOpen = ref(false)

const select = (value: string): void => {
  isOpen.value = false
  emit('update:modelValue', value)
}
</script>

<template>
  <div class="link-group-picker">
    <button
      type="button"
      class="link-group-picker__trigger"
      @click="isOpen = !isOpen"
    >
      <span>{{ props.modelValue }}</span>
      <svg class="link-group-picker__chevron" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
        <path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 011.06.02L10 11.168l3.71-3.938a.75.75 0 111.08 1.04l-4.25 4.5a.75.75 0 01-1.08 0l-4.25-4.5a.75.75 0 01.02-1.06z" clip-rule="evenodd" />
      </svg>
    </button>
    <div
      v-if="isOpen"
      class="link-group-picker__panel"
    >
      <div class="link-group-picker__section">
        <span class="link-group-picker__section-label">A – Z</span>
        <div class="link-group-picker__grid">
          <button
            v-for="letter in 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'"
            :key="letter"
            type="button"
            class="link-group-picker__option"
            :class="{ 'link-group-picker__option_active': props.modelValue === letter }"
            @click="select(letter)"
          >
            {{ letter }}
          </button>
        </div>
      </div>
      <div class="link-group-picker__section">
        <span class="link-group-picker__section-label">0 – 11</span>
        <div class="link-group-picker__grid">
          <button
            v-for="n in 12"
            :key="n - 1"
            type="button"
            class="link-group-picker__option"
            :class="{ 'link-group-picker__option_active': props.modelValue === String(n - 1) }"
            @click="select(String(n - 1))"
          >
            {{ n - 1 }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style lang="scss">
.link-group-picker {
  position: relative;
  width: 92px;

  &__trigger {
    width: 100%;
    height: 28px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 8px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    cursor: pointer;
    font-size: 12px;
    line-height: 1;

    &:hover {
      border-color: var(--app-accent);
    }
  }

  &__chevron {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    color: var(--app-muted);
  }

  &__panel {
    position: absolute;
    top: calc(100% + 4px);
    right: 0;
    z-index: 20;
    width: 220px;
    padding: 8px;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-md);
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.4);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  &__section {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  &__section-label {
    font-size: 10px;
    color: var(--app-muted);
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  &__grid {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 2px;
  }

  &__option {
    height: 24px;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    font-size: 11px;
    line-height: 1;
    cursor: pointer;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  &__option_active {
    background: color-mix(in srgb, var(--app-accent), transparent 78%);
    border-color: var(--app-accent);
  }
}
</style>
