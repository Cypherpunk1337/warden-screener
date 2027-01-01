<script setup lang="ts">
import { computed, ref } from 'vue'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import type { WidgetInstance } from '../model/useWorkspaces'
import { UiTermCoinSelect, UiTermModal } from '@/shared/ui/terminal'
import AppWorkspaceEventFeedSettings from './AppWorkspaceEventFeedSettings.vue'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'start-link': []
}>()

const coin = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  return typeof ba === 'string' && ba.length > 0 ? ba : ''
})

const isLinked = computed<boolean>(() => props.widget.linkedTo !== null)

const isSettingsOpen = ref(false)
const settingsRef = ref<{ save: () => void; resetToDefaults: () => void } | null>(null)

const saveSettings = (): void => {
  settingsRef.value?.save()
  isSettingsOpen.value = false
}

const resetSettings = (): void => {
  settingsRef.value?.resetToDefaults()
}

const { searchIndex } = useSymbolsData()

</script>

<template>
  <div class="ws-event-feed-header">
    <UiTermCoinSelect
      :model-value="coin"
      :search-index="searchIndex"
      all-label="Все монеты"
      @update:model-value="emit('update:config', { baseAsset: $event })"
    >
      <template #trigger="{ open }">
        <button
          type="button"
          class="ws-event-feed-header__coin"
          aria-label="Сменить монету"
          @click="open"
        >
          <span
            v-if="coin"
            class="ws-event-feed-header__coin-value"
          >{{ coin }}</span>
          <span
            v-else
            class="ws-event-feed-header__coin-all"
          >Все монеты</span>
          <span class="ws-event-feed-header__coin-label">События</span>
        </button>
      </template>
    </UiTermCoinSelect>
    <span class="ws-event-feed-header__spacer"></span>
    <button
      type="button"
      class="ws-event-feed-header__btn"
      :class="{ 'ws-event-feed-header__btn_active': isSettingsOpen }"
      data-ws-tooltip="Настройки ленты"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Настройки ленты"
      @mousedown.stop
      @click="isSettingsOpen = true"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.375.313.687.645.87.074.04.147.083.22.127.325.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.241-.438.613-.43.992a7.03 7.03 0 010 .255c-.008.378.137.75.43.991l1.004.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.47 6.47 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.281c-.09.543-.56.94-1.11.94h-2.594c-.55 0-1.02-.397-1.11-.94l-.213-1.28c-.062-.375-.312-.687-.644-.87a6.52 6.52 0 01-.22-.128c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.241.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.991l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.086.22-.128.332-.183.582-.495.644-.869l.214-1.28z" />
        <path d="M15 12a3 3 0 11-6 0 3 3 0 016 0z" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-event-feed-header__btn"
      :class="{ 'ws-event-feed-header__btn_active': isLinked }"
      :data-ws-tooltip="isLinked ? 'Сменить связь' : 'Связать с виджетом'"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Связать с виджетом"
      @mousedown.stop
      @click="emit('start-link')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
        <path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-event-feed-header__btn"
      data-ws-tooltip="Удалить виджет"
      data-ws-tooltip-placement="bottom-end"
      aria-label="Удалить виджет"
      @mousedown.stop
      @click="emit('remove')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 18L18 6M6 6l12 12" />
      </svg>
    </button>

    <UiTermModal
      :open="isSettingsOpen"
      title="Настройки ленты событий"
      @close="isSettingsOpen = false"
    >
      <AppWorkspaceEventFeedSettings
        ref="settingsRef"
        :widget="widget"
        @update:config="emit('update:config', $event)"
      />
      <template #footer>
        <div class="ws-event-feed-header__footer">
          <button
            type="button"
            class="ws-event-feed-header__reset"
            @click="resetSettings"
          >
            Сбросить
          </button>
          <button
            type="button"
            class="ws-event-feed-header__save"
            @click="saveSettings"
          >
            Сохранить
          </button>
        </div>
      </template>
    </UiTermModal>

  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-event-feed-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-event-feed-header__coin {
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
    padding: 4px 8px;
    border: none;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    border-radius: var(--app-radius-sm);
    font: inherit;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-event-feed-header__coin-value {
    font-size: 13px;
    font-weight: 600;
  }

  & .ws-event-feed-header__coin-all {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-muted);
  }

  & .ws-event-feed-header__coin-label {
    font-size: 11px;
    color: var(--app-muted);
  }

  & .ws-event-feed-header__spacer {
    flex: 1;
  }

  & .ws-event-feed-header__btn {
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    position: relative;
    flex-shrink: 0;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

  & .ws-event-feed-header__btn_active {
    color: var(--app-accent);
  }

}

.ws-event-feed-header__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
}

.ws-event-feed-header__reset {
  height: 36px;
  padding: 0 16px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  font: inherit;
  font-size: 0.86rem;
  cursor: pointer;

  &:hover {
    color: var(--app-text);
    border-color: var(--app-text);
  }
}

.ws-event-feed-header__save {
  height: 36px;
  padding: 0 24px;
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  background: var(--app-accent);
  color: #fff;
  font: inherit;
  font-size: 0.86rem;
  font-weight: 600;
  cursor: pointer;

  &:hover {
    background: color-mix(in srgb, var(--app-accent), white 12%);
  }
}

</style>
