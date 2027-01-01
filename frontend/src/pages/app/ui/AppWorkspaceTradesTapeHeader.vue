<script setup lang="ts">
import { UiTermCoinSelect } from '@/shared/ui/terminal'
import { computed } from 'vue'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { tradesTapeSettingsOpen } from '../model/tradesTape/uiState'
import type { WidgetInstance } from '../model/useWorkspaces'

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

const settingsOpen = computed<boolean>(() => tradesTapeSettingsOpen[props.widget.id] === true)

const toggleSettings = (): void => {
  tradesTapeSettingsOpen[props.widget.id] = !tradesTapeSettingsOpen[props.widget.id]
}

const { searchIndex } = useSymbolsData()

</script>

<template>
  <div class="ws-trades-tape-header">
    <UiTermCoinSelect
      :model-value="coin"
      :search-index="searchIndex"
      @update:model-value="emit('update:config', { baseAsset: $event })"
    >
      <template #trigger="{ open }">
        <button
          type="button"
          class="ws-trades-tape-header__coin"
          data-ws-tooltip="Сменить монету"
          data-ws-tooltip-placement="bottom-start"
          aria-label="Сменить монету"
          @click="open"
        >
          <span
            v-if="coin"
            class="ws-trades-tape-header__coin-value"
          >{{ coin }}</span>
          <span
            v-else
            class="ws-trades-tape-header__coin-placeholder"
          >Монета</span>
          <span class="ws-trades-tape-header__coin-label">Лента</span>
        </button>
      </template>
    </UiTermCoinSelect>
    <span class="ws-trades-tape-header__spacer"></span>
    <button
      type="button"
      class="ws-trades-tape-header__btn"
      :class="{ 'ws-trades-tape-header__btn_active': isLinked }"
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
      class="ws-trades-tape-header__btn"
      :class="{ 'ws-trades-tape-header__btn_active': settingsOpen }"
      data-ws-tooltip="Настройки"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Настройки"
      @mousedown.stop
      @click="toggleSettings"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.325.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 0 1 1.37.49l1.296 2.247a1.125 1.125 0 0 1-.26 1.431l-1.003.827c-.293.241-.438.613-.43.992a7.723 7.723 0 0 1 0 .255c-.008.378.137.75.43.991l1.004.827c.424.35.534.955.26 1.43l-1.298 2.247a1.125 1.125 0 0 1-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.47 6.47 0 0 1-.22.128c-.331.183-.581.495-.644.869l-.213 1.281c-.09.543-.56.94-1.11.94h-2.594c-.55 0-1.019-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 0 1-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 0 1-1.369-.49l-1.297-2.247a1.125 1.125 0 0 1 .26-1.431l1.004-.827c.292-.24.437-.613.43-.991a6.932 6.932 0 0 1 0-.255c.007-.38-.138-.751-.43-.992l-1.004-.827a1.125 1.125 0 0 1-.26-1.43l1.297-2.247a1.125 1.125 0 0 1 1.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.086.22-.128.332-.183.582-.495.644-.869l.213-1.281Z" />
        <path d="M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-trades-tape-header__btn"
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

  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-trades-tape-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-trades-tape-header__coin {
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
    position: relative;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-trades-tape-header__coin-value {
    font-size: 13px;
    font-weight: 600;
  }

  & .ws-trades-tape-header__coin-placeholder {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-muted);
  }

  & .ws-trades-tape-header__coin-label {
    font-size: 11px;
    color: var(--app-muted);
  }

  & .ws-trades-tape-header__spacer {
    flex: 1;
  }

  & .ws-trades-tape-header__btn {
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

  & .ws-trades-tape-header__btn_active {
    color: var(--app-accent);
  }
}
</style>
