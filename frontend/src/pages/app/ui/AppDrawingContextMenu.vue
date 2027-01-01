<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { DRAWING_COLORS } from '../model/useChartDrawings'

type DrawingMenuKind = 'trend' | 'level' | 'alert'

interface Props {
  drawingId: string
  x: number
  y: number
  hasAlert: boolean
  color: string
  extendLeft: boolean
  extendRight: boolean
  isServer?: boolean
  kind?: DrawingMenuKind
}

const props = withDefaults(defineProps<Props>(), {
  isServer: false,
  kind: 'trend',
})

const DELETE_TOOLTIPS: Record<DrawingMenuKind, string> = {
  trend: 'Удалить трендовую',
  level: 'Удалить уровень',
  alert: 'Удалить алерт',
}

const deleteTooltip = computed(() => DELETE_TOOLTIPS[props.kind])

const emit = defineEmits<{
  (event: 'delete', drawingId: string): void
  (event: 'open-alert', drawingId: string): void
  (event: 'set-color', payload: { drawingId: string; color: string }): void
  (event: 'set-extend-left', payload: { drawingId: string; value: boolean }): void
  (event: 'set-extend-right', payload: { drawingId: string; value: boolean }): void
  (event: 'close'): void
}>()

const menuRef = ref<HTMLElement | null>(null)
const left = ref(props.x)
const top = ref(props.y)
const positioned = ref(false)
const extendOpen = ref(false)
const extendUp = ref(false)

const place = (): void => {
  const el = menuRef.value
  if (!el) return
  const margin = 8
  const gap = 6
  const w = el.offsetWidth
  const h = el.offsetHeight
  let l = props.x + gap
  if (l + w + margin > window.innerWidth) l = props.x - w - gap
  if (l < margin) l = margin
  let t = props.y + gap
  if (t + h + margin > window.innerHeight) t = props.y - h - gap
  if (t < margin) t = margin
  left.value = l
  top.value = t
  positioned.value = true
}

const onDelete = (): void => {
  emit('delete', props.drawingId)
}

const onAlert = (): void => {
  emit('open-alert', props.drawingId)
}

const onColor = (color: string): void => {
  emit('set-color', { drawingId: props.drawingId, color })
}

const toggleExtendMenu = (): void => {
  if (!extendOpen.value) {
    const el = menuRef.value
    extendUp.value = el ? el.getBoundingClientRect().bottom + 96 > window.innerHeight : false
  }
  extendOpen.value = !extendOpen.value
}

const onToggleLeft = (): void => {
  emit('set-extend-left', { drawingId: props.drawingId, value: !props.extendLeft })
}

const onToggleRight = (): void => {
  emit('set-extend-right', { drawingId: props.drawingId, value: !props.extendRight })
}

const onDocumentMouseDown = (e: MouseEvent): void => {
  const target = e.target as HTMLElement | null
  if (!target?.closest('.trend-menu')) {
    emit('close')
    return
  }
  if (extendOpen.value && !target.closest('.trend-menu__extend-wrap')) {
    extendOpen.value = false
  }
}

const onKeyDown = (e: KeyboardEvent): void => {
  if (e.key !== 'Escape') return
  if (extendOpen.value) {
    extendOpen.value = false
    return
  }
  emit('close')
}

watch(
  () => [props.x, props.y],
  () => {
    positioned.value = false
    void nextTick(place)
  },
)

onMounted(() => {
  document.addEventListener('mousedown', onDocumentMouseDown, true)
  document.addEventListener('keydown', onKeyDown)
  void nextTick(place)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocumentMouseDown, true)
  document.removeEventListener('keydown', onKeyDown)
})
</script>

<template>
  <div
    ref="menuRef"
    class="trend-menu"
    :style="{ left: `${left}px`, top: `${top}px`, visibility: positioned ? 'visible' : 'hidden' }"
  >
    <button
      v-if="props.kind === 'trend'"
      type="button"
      class="trend-menu__btn"
      :class="{ 'trend-menu__btn_active': props.hasAlert }"
      :data-tooltip="props.hasAlert ? 'Настроить алерт' : 'Включить алерт'"
      @click="onAlert"
    >
      <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
        <path
          d="M10 3a3.5 3.5 0 0 0-3.5 3.5v2.1c0 .8-.25 1.6-.72 2.24L4.5 13h11l-1.28-2.16A3.7 3.7 0 0 1 13.5 8.6V6.5A3.5 3.5 0 0 0 10 3Z"
          stroke="currentColor"
          stroke-width="1.4"
          stroke-linejoin="round"
        />
        <path
          d="M8.5 15a1.5 1.5 0 0 0 3 0"
          stroke="currentColor"
          stroke-width="1.4"
          stroke-linecap="round"
        />
      </svg>
    </button>
    <button
      v-if="!props.isServer"
      type="button"
      class="trend-menu__btn trend-menu__btn_danger"
      :data-tooltip="deleteTooltip"
      @click="onDelete"
    >
      <svg viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
        <path
          fill-rule="evenodd"
          d="M8.75 1A2.75 2.75 0 0 0 6 3.75v.443c-.795.077-1.584.176-2.365.298a.75.75 0 1 0 .23 1.482l.149-.022.841 10.518A2.75 2.75 0 0 0 7.596 19h4.807a2.75 2.75 0 0 0 2.742-2.53l.841-10.519.149.023a.75.75 0 0 0 .23-1.482A41.03 41.03 0 0 0 14 4.193V3.75A2.75 2.75 0 0 0 11.25 1h-2.5ZM10 4c.84 0 1.673.025 2.5.075V3.75c0-.69-.56-1.25-1.25-1.25h-2.5c-.69 0-1.25.56-1.25 1.25v.325C8.327 4.025 9.16 4 10 4ZM8.58 7.72a.75.75 0 0 0-1.5.06l.3 7.5a.75.75 0 1 0 1.5-.06l-.3-7.5Zm4.34.06a.75.75 0 1 0-1.5-.06l-.3 7.5a.75.75 0 1 0 1.5.06l.3-7.5Z"
          clip-rule="evenodd"
        />
      </svg>
    </button>
    <div v-if="!props.isServer && props.kind !== 'alert'" class="trend-menu__divider" />
    <div v-if="!props.isServer && props.kind !== 'alert'" class="trend-menu__colors">
      <button
        v-for="swatch in DRAWING_COLORS"
        :key="swatch"
        type="button"
        class="trend-menu__swatch"
        :class="{ 'trend-menu__swatch_active': swatch === props.color }"
        :style="{ background: swatch }"
        :aria-label="`Цвет ${swatch}`"
        @click="onColor(swatch)"
      />
    </div>
    <div
      v-if="!props.isServer && props.kind === 'trend'"
      class="trend-menu__divider"
    />
    <div
      v-if="!props.isServer && props.kind === 'trend'"
      class="trend-menu__extend-wrap"
    >
      <button
        type="button"
        class="trend-menu__btn"
        :class="{ 'trend-menu__btn_active': props.extendLeft || props.extendRight }"
        data-tooltip="Удлинять линию"
        @click="toggleExtendMenu"
      >
        <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
          <path
            d="M3 10h14"
            stroke="currentColor"
            stroke-width="1.4"
            stroke-linecap="round"
          />
          <path
            d="M6.5 6.5 3 10l3.5 3.5"
            stroke="currentColor"
            stroke-width="1.4"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
          <path
            d="M13.5 6.5 17 10l-3.5 3.5"
            stroke="currentColor"
            stroke-width="1.4"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </button>
      <div
        v-if="extendOpen"
        class="trend-menu__extend-pop"
        :class="{ 'trend-menu__extend-pop_up': extendUp }"
      >
        <button
          type="button"
          class="trend-menu__extend-opt"
          @click="onToggleLeft"
        >
          <span
            class="trend-menu__check"
            :class="{ 'trend-menu__check_on': props.extendLeft }"
          >
            <svg v-if="props.extendLeft" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <path
                d="M3.5 8.5 6.5 11.5 12.5 5"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
            </svg>
          </span>
          <span>Удлинять влево</span>
        </button>
        <button
          type="button"
          class="trend-menu__extend-opt"
          @click="onToggleRight"
        >
          <span
            class="trend-menu__check"
            :class="{ 'trend-menu__check_on': props.extendRight }"
          >
            <svg v-if="props.extendRight" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <path
                d="M3.5 8.5 6.5 11.5 12.5 5"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
            </svg>
          </span>
          <span>Удлинять вправо</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.trend-menu {
  position: fixed;
  z-index: 900;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px;
  background: var(--app-surface-strong);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.4);

  &__divider {
    width: 1px;
    align-self: stretch;
    margin: 2px;
    background: var(--app-border);
  }

  &__btn {
    position: relative;
    width: 26px;
    height: 26px;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;

    svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: rgb(var(--app-overlay-rgb) / 6%);
    }

    &::after {
      content: attr(data-tooltip);
      position: absolute;
      top: calc(100% + 6px);
      left: 50%;
      transform: translateX(-50%);
      padding: 3px 6px;
      border-radius: var(--app-radius-sm);
      background: var(--app-surface-strong, #2a2a2e);
      border: 1px solid var(--app-border, #333);
      color: var(--app-text, #e2e8f0);
      font-size: 11px;
      white-space: nowrap;
      pointer-events: none;
      opacity: 0;
      z-index: 30;
      transition: opacity 0.1s ease;
    }

    &:hover:not(:focus)::after {
      opacity: 1;
    }
  }

  &__btn_active {
    color: var(--app-accent);

    &:hover {
      color: var(--app-accent);
    }
  }

  &__btn_danger:hover {
    color: var(--app-danger, #ef4444);
    background: color-mix(in srgb, var(--app-danger, #ef4444), transparent 88%);
  }

  &__colors {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  &__swatch {
    width: 16px;
    height: 16px;
    padding: 0;
    border: 1px solid rgb(var(--app-overlay-rgb) / 15%);
    border-radius: 50%;
    cursor: pointer;
  }

  &__swatch_active {
    border-color: var(--app-text-strong);
    outline: 1px solid var(--app-accent);
    outline-offset: 1px;
  }

  &__extend-wrap {
    position: relative;
    display: inline-flex;
  }

  &__extend-pop {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 4px;
    min-width: 168px;
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: 8px;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.45);
    z-index: 40;
  }

  &__extend-pop_up {
    top: auto;
    bottom: calc(100% + 6px);
  }

  &__extend-opt {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 8px;
    border: none;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    font-size: 12px;
    cursor: pointer;
    text-align: left;
    white-space: nowrap;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 6%);
    }
  }

  &__check {
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--app-border);
    border-radius: 4px;
    color: var(--app-text-strong);

    svg {
      width: 12px;
      height: 12px;
      display: block;
    }
  }

  &__check_on {
    background: var(--app-accent);
    border-color: var(--app-accent);
  }
}
</style>
