<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { WATCHLIST_GROUPS, WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'

const props = defineProps<{
  x: number
  y: number
  group: WatchlistGroup | null
  allOption?: boolean
  allActive?: boolean
}>()

const emit = defineEmits<{
  select: [group: WatchlistGroup | null]
  selectAll: []
  close: []
}>()

const VIEWPORT_MARGIN = 8

const rootEl = ref<HTMLElement | null>(null)
const position = ref({ x: props.x, y: props.y })
const isReady = ref(false)

const onDocumentClick = (): void => emit('close')

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  void nextTick(() => {
    const el = rootEl.value
    if (el) {
      const rect = el.getBoundingClientRect()
      let x = props.x
      let y = props.y
      if (rect.right > window.innerWidth - VIEWPORT_MARGIN) {
        x = Math.max(VIEWPORT_MARGIN, window.innerWidth - VIEWPORT_MARGIN - rect.width)
      }
      if (rect.bottom > window.innerHeight - VIEWPORT_MARGIN) {
        y = Math.max(VIEWPORT_MARGIN, window.innerHeight - VIEWPORT_MARGIN - rect.height)
      }
      position.value = { x, y }
    }
    isReady.value = true
  })
})

onBeforeUnmount(() => document.removeEventListener('click', onDocumentClick))
</script>

<template>
  <Teleport to="body">
    <div
      ref="rootEl"
      class="watch-group-picker"
      :style="{
        top: position.y + 'px',
        left: position.x + 'px',
        visibility: isReady ? 'visible' : 'hidden',
      }"
      @click.stop
    >
      <button
        v-if="props.allOption"
        type="button"
        class="watch-group-picker__option watch-group-picker__option_all"
        :class="{ 'watch-group-picker__option_active': props.allActive }"
        title="Все избранные"
        @click="emit('selectAll')"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path
            fill="currentColor"
            d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"
          />
        </svg>
      </button>
      <button
        v-for="g in WATCHLIST_GROUPS"
        :key="g"
        type="button"
        class="watch-group-picker__option"
        :class="{ 'watch-group-picker__option_active': props.group === g }"
        :style="{ '--wg-color': WATCHLIST_GROUP_COLORS[g] }"
        @click="emit('select', props.group === g ? null : g)"
      />
    </div>
  </Teleport>
</template>

<style lang="scss">
.watch-group-picker {
  position: fixed;
  z-index: 1000;
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 9px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.45);
}

.watch-group-picker__option {
  width: 16px;
  height: 16px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: var(--wg-color);
  cursor: pointer;
  transition: transform 0.1s;
}

.watch-group-picker__option:hover {
  transform: scale(1.2);
}

.watch-group-picker__option_active {
  box-shadow: 0 0 0 2px var(--app-surface), 0 0 0 3.5px var(--wg-color);
}

.watch-group-picker__option_all {
  --wg-color: var(--app-text);
  background: transparent;
  color: var(--app-muted);
  display: flex;
  align-items: center;
  justify-content: center;
}

.watch-group-picker__option_all:hover {
  color: var(--app-text);
}

.watch-group-picker__option_all.watch-group-picker__option_active {
  color: var(--app-text);
}

.watch-group-picker__option_all svg {
  width: 16px;
  height: 16px;
  display: block;
}
</style>
