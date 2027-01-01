<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useIsMobile } from '@/shared/composables/useIsMobile'

type ViewMode = 'grid' | 'densities' | 'scalping' | 'workspaces'

interface Props {
  viewMode: ViewMode
}

const props = defineProps<Props>()

const emit = defineEmits<{
  viewModeChange: [mode: ViewMode]
  settingsOpen: []
}>()

const HEADER_COLLAPSED_STORAGE_KEY = 'app-header-collapsed'

const readCollapsed = (): boolean => {
  try {
    return localStorage.getItem(HEADER_COLLAPSED_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

const isCollapsed = ref<boolean>(readCollapsed())
const isMobile = useIsMobile()
const isCollapsedEffective = computed<boolean>(() => isCollapsed.value && !isMobile.value)

const toggleCollapsed = (): void => {
  isCollapsed.value = !isCollapsed.value
  try {
    localStorage.setItem(HEADER_COLLAPSED_STORAGE_KEY, isCollapsed.value ? '1' : '0')
  } catch {}
  void nextTick(syncIndicator)
}

const INDICATOR_TEXT_GAP = 6

const tabsRef = ref<HTMLElement | null>(null)
const indicatorLeft = ref(0)
const indicatorWidth = ref(0)
const indicatorTop = ref(0)
const isIndicatorReady = ref(false)
let tabsObserver: ResizeObserver | null = null

const syncIndicator = (): void => {
  const host = tabsRef.value
  if (!host) return
  const active = host.querySelector<HTMLElement>('.app-page__view-tab_active')
  const label = active?.querySelector<HTMLElement>('span')
  if (!active || !label) {
    indicatorWidth.value = 0
    return
  }
  const hostRect = host.getBoundingClientRect()
  const labelRect = label.getBoundingClientRect()
  indicatorLeft.value = labelRect.left - hostRect.left
  indicatorWidth.value = labelRect.width
  indicatorTop.value = labelRect.bottom - hostRect.top + INDICATOR_TEXT_GAP
}

watch(() => props.viewMode, () => {
  void nextTick(syncIndicator)
})

onMounted(() => {
  syncIndicator()
  requestAnimationFrame(() => {
    isIndicatorReady.value = true
  })
  const host = tabsRef.value
  if (host) {
    tabsObserver = new ResizeObserver(syncIndicator)
    tabsObserver.observe(host)
  }
})

onBeforeUnmount(() => {
  tabsObserver?.disconnect()
  tabsObserver = null
})
</script>

<template>
  <header
    class="app-page__header"
    :class="{ 'app-page__header_collapsed': isCollapsedEffective }"
  >
    <button
      type="button"
      class="app-page__header-collapse"
      :aria-label="isCollapsed ? 'Закрепить шапку' : 'Свернуть шапку'"
      :aria-expanded="!isCollapsed"
      :data-ws-tooltip="isCollapsed ? 'Закрепить шапку' : 'Свернуть шапку'"
      data-ws-tooltip-placement="bottom-end"
      @click="toggleCollapsed"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.4"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 15l6-6 6 6" />
      </svg>
    </button>

    <div class="app-page__header-inner">
      <div
        class="app-page__logo"
        aria-label="Warden"
      >
        <img
          class="app-page__logo-icon"
          src="/logo.svg"
          alt=""
        >
        <span class="app-page__logo-text">WARDEN</span>
      </div>

      <div
        ref="tabsRef"
        class="app-page__view-tabs"
        role="tablist"
        aria-label="Режим отображения"
      >
        <button
          type="button"
          role="tab"
          class="app-page__view-tab"
          :class="{ 'app-page__view-tab_active': viewMode === 'grid' }"
          :aria-selected="viewMode === 'grid'"
          @click="viewMode !== 'grid' && emit('viewModeChange', 'grid')"
        >
          <span>Карта рынка</span>
        </button>
        <button
          type="button"
          role="tab"
          class="app-page__view-tab"
          :class="{ 'app-page__view-tab_active': viewMode === 'densities' }"
          :aria-selected="viewMode === 'densities'"
          data-testid="app-view-densities"
          @click="viewMode !== 'densities' && emit('viewModeChange', 'densities')"
        >
          <span>Плотности</span>
        </button>
        <button
          v-if="!isMobile"
          type="button"
          role="tab"
          class="app-page__view-tab"
          :class="{ 'app-page__view-tab_active': viewMode === 'scalping' }"
          :aria-selected="viewMode === 'scalping'"
          @click="viewMode !== 'scalping' && emit('viewModeChange', 'scalping')"
        >
          <span>Скальпинг</span>
        </button>
        <button
          v-if="!isMobile"
          type="button"
          role="tab"
          class="app-page__view-tab"
          :class="{ 'app-page__view-tab_active': viewMode === 'workspaces' }"
          :aria-selected="viewMode === 'workspaces'"
          @click="viewMode !== 'workspaces' && emit('viewModeChange', 'workspaces')"
        >
          <span>Workspace</span>
        </button>
        <span
          class="app-page__view-tab-indicator"
          :class="{ 'app-page__view-tab-indicator_ready': isIndicatorReady }"
          :style="{ transform: `translateX(${indicatorLeft}px)`, width: `${indicatorWidth}px`, top: `${indicatorTop}px` }"
        />
      </div>

      <div class="app-page__header-actions">
        <slot name="actions" />
        <button
          type="button"
          class="app-page__header-settings-btn"
          aria-label="Open settings"
          data-testid="app-settings-open"
          @click="emit('settingsOpen')"
        >
          <svg
            class="app-page__header-settings-icon"
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="currentColor"
            aria-hidden="true"
          >
            <path
              fill-rule="evenodd"
              clip-rule="evenodd"
              d="M11.078 2.25c-.917 0-1.699.663-1.85 1.567L9.05 4.889c-.02.12-.115.26-.297.348a7.493 7.493 0 0 0-.986.57c-.166.115-.334.126-.45.083L6.3 5.508a1.875 1.875 0 0 0-2.282.819l-.922 1.597a1.875 1.875 0 0 0 .432 2.385l.84.692c.095.078.17.229.154.43a7.598 7.598 0 0 0 0 1.139c.015.2-.059.352-.153.43l-.841.692a1.875 1.875 0 0 0-.432 2.385l.922 1.597a1.875 1.875 0 0 0 2.282.818l1.019-.382c.115-.043.283-.031.45.082.312.214.641.405.985.57.182.088.277.228.297.35l.178 1.071c.151.904.933 1.567 1.85 1.567h1.844c.916 0 1.699-.663 1.85-1.567l.178-1.072c.02-.12.114-.26.297-.349.344-.165.673-.356.985-.57.167-.114.335-.125.45-.082l1.02.382a1.875 1.875 0 0 0 2.28-.819l.923-1.597a1.875 1.875 0 0 0-.432-2.385l-.84-.692c-.095-.078-.17-.229-.154-.43a7.614 7.614 0 0 0 0-1.139c-.016-.2.059-.352.153-.43l.84-.692c.708-.582.891-1.59.433-2.385l-.922-1.597a1.875 1.875 0 0 0-2.282-.818l-1.02.382c-.114.043-.282.031-.449-.083a7.49 7.49 0 0 0-.985-.57c-.183-.087-.277-.227-.297-.348l-.179-1.072a1.875 1.875 0 0 0-1.85-1.567h-1.843ZM12 15.75a3.75 3.75 0 1 0 0-7.5 3.75 3.75 0 0 0 0 7.5Z"
            />
          </svg>
          <span>Настройки</span>
        </button>
      </div>
    </div>
  </header>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__header {
    --app-header-height: 32px;
    --app-header-collapsed-height: 12px;

    position: relative;
    z-index: 71;
    height: var(--app-header-height);
    flex-shrink: 0;
    border-bottom: 1px solid var(--grid-separator-color);

    background-color: var(--app-surface-solid);
    font-size: 14px;
    transition: height 0.16s ease;
  }

  & .app-page__header-inner {
    display: flex;
    align-items: stretch;
    justify-content: center;
    height: var(--app-header-height);
    padding: 0 8px;
  }

  & .app-page__header_collapsed {
    height: var(--app-header-collapsed-height);
  }

  & .app-page__header_collapsed .app-page__header-inner {
    position: absolute;
    top: 0;
    left: 0;
    right: 0;
    border-bottom: 1px solid var(--grid-separator-color);
    background-color: var(--app-surface-solid);
    transform: translateY(-100%);
    transition: transform 0.16s ease;
  }

  & .app-page__header_collapsed:hover .app-page__header-inner {
    transform: translateY(0);
  }

  & .app-page__header-collapse {
    position: absolute;
    right: 8px;
    top: 50%;
    z-index: 2;
    transform: translateY(-50%);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 16px;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    transition: top 0.16s ease, height 0.16s ease;

    & > svg {
      width: 11px;
      height: 11px;
      display: block;
      transition: transform 0.16s ease;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

  & .app-page__header_collapsed .app-page__header-collapse {
    height: var(--app-header-collapsed-height);
    border: none;
    border-radius: 0;
    background: transparent;

    & > svg {
      width: 10px;
      height: 10px;
      transform: rotate(180deg);
    }

    &:hover {
      color: var(--app-text);
      background: transparent;
    }
  }

  & .app-page__header_collapsed:hover .app-page__header-collapse {
    top: calc(var(--app-header-height) / 2);
    height: 16px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;

    & > svg {
      width: 11px;
      height: 11px;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

  & .app-page__logo {
    position: absolute;
    left: 8px;
    top: 50%;
    transform: translateY(-50%);
    display: inline-flex;
    align-items: flex-end;
    gap: 8px;
    user-select: none;
    pointer-events: none;
  }

  & .app-page__logo-icon {
    height: 1.4rem;
    width: auto;
    display: block;
    flex-shrink: 0;
    margin-top: -0.35rem;
  }

  & .app-page__logo-text {
    color: var(--app-text-strong);
    font-family: 'Space Grotesk', sans-serif;
    font-size: 1rem;
    font-weight: 700;
    letter-spacing: 0.1em;
    line-height: 1;
  }

  & .app-page__view-tabs {
    position: relative;
    display: flex;
    align-items: stretch;
    gap: 0;
  }

  & .app-page__view-tab {
    position: relative;
    height: 100%;
    padding: 0 14px;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    line-height: 1;
    font-family: inherit;
    font-size: 14px;
    transition: color 0.2s ease;

    &:hover {
      color: var(--app-text-strong);
    }

    & > span {
      position: relative;
      top: -1px;
    }
  }

  & .app-page__view-tab_active {
    color: var(--app-accent);
    cursor: default;

    &:hover {
      color: var(--app-accent);
    }

  }

  & .app-page__view-tab-indicator {
    position: absolute;
    left: 0;
    top: 0;
    height: 2px;
    border-radius: 1px;
    background: var(--app-accent);
    pointer-events: none;
  }

  & .app-page__view-tab-indicator_ready {
    transition: transform 0.25s cubic-bezier(0.22, 1, 0.36, 1), width 0.25s cubic-bezier(0.22, 1, 0.36, 1);
  }

  & .app-page__header-actions {
    position: absolute;
    right: 34px;
    top: 50%;
    transform: translateY(-50%);
    display: flex;
    align-items: center;
    gap: 4px;
  }

  & .app-page__header-settings-btn {
    height: 24px;
    padding: 0 10px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    box-sizing: border-box;
    white-space: nowrap;
    line-height: 1;
    font-family: inherit;
    font-size: 14px;

    &:hover {
      background: var(--app-surface-strong);
    }

    & > span {
      position: relative;
      top: -1px;
    }
  }

  & .app-page__header-settings-icon {
    position: relative;
    top: -1px;
    width: 14px;
    height: 14px;
    display: block;
    pointer-events: none;
    flex-shrink: 0;
  }
}

.app-page.app-page_mobile {
  & .app-page__header {
    --app-header-height: 40px;
  }

  & .app-page__logo-text,
  & .app-page__header-collapse {
    display: none;
  }

  & .app-page__logo-icon {
    margin-top: 0;
  }

  & .app-page__header-actions {
    right: 6px;
  }

  & .app-page__header-settings-btn {
    width: 32px;
    height: 32px;
    padding: 0;
    justify-content: center;

    & > span {
      display: none;
    }
  }

  & .app-page__header-settings-icon {
    top: 0;
    width: 18px;
    height: 18px;
  }
}
</style>
