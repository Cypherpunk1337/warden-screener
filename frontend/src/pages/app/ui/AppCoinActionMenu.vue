<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'
import UiTermMenuItem from '@/shared/ui/terminal/menu-item/ui/UiTermMenuItem.vue'
import type { DensityOpenPayload } from '../model/density/workspaceContext'

const props = defineProps<{
  x: number
  y: number
  payload: DensityOpenPayload
}>()

const emit = defineEmits<{
  'open-chart': [payload: DensityOpenPayload]
  'open-tigertrade': [payload: DensityOpenPayload]
  'open-vataga': [payload: DensityOpenPayload]
  close: []
}>()

const MARGIN = 8

const menuRef = ref<HTMLElement | null>(null)
const pos = ref<{ x: number; y: number }>({ x: props.x, y: props.y })
const ready = ref(false)

const place = (): void => {
  const el = menuRef.value
  if (!el) {
    pos.value = { x: props.x, y: props.y }
    ready.value = true
    return
  }
  const rect = el.getBoundingClientRect()
  let x = props.x
  let y = props.y
  if (x + rect.width > window.innerWidth - MARGIN) x = Math.max(MARGIN, window.innerWidth - MARGIN - rect.width)
  if (y + rect.height > window.innerHeight - MARGIN) y = Math.max(MARGIN, window.innerHeight - MARGIN - rect.height)
  pos.value = { x, y }
  ready.value = true
}

onMounted(place)

watch(
  () => [props.x, props.y],
  () => {
    ready.value = false
    pos.value = { x: props.x, y: props.y }
    void nextTick(place)
  },
)

const onChart = (): void => {
  emit('open-chart', props.payload)
  emit('close')
}

const onTigerTrade = (): void => {
  emit('open-tigertrade', props.payload)
  emit('close')
}

const onVataga = (): void => {
  emit('open-vataga', props.payload)
  emit('close')
}
</script>

<template>
  <Teleport to="body">
    <div
      ref="menuRef"
      class="coin-action-menu"
      :style="{
        top: `${pos.y}px`,
        left: `${pos.x}px`,
        visibility: ready ? 'visible' : 'hidden',
      }"
      @click.stop
      @mousedown.stop
    >
      <UiTermMenuItem @click="onChart">
        Открыть график
      </UiTermMenuItem>
      <UiTermMenuItem
        class="coin-action-menu__item--tigertrade"
        @click="onTigerTrade"
      >
        <svg
          class="coin-action-menu__icon"
          viewBox="101 116 309 280"
          aria-hidden="true"
        >
          <path d="M248.587 178.404L155.887 116H355.107L262.402 178.404C258.227 181.215 252.763 181.215 248.587 178.404Z" fill="currentColor" />
          <path d="M410.086 268.73V214.835L368.368 242.928C361.549 247.52 357.46 255.2 357.46 263.417V317.312L399.178 289.219C405.998 284.627 410.086 276.947 410.086 268.73Z" fill="currentColor" />
          <path d="M264.286 336.789L323.542 396H187.544L246.801 336.789C251.629 331.964 259.457 331.964 264.286 336.789Z" fill="currentColor" />
          <path d="M153.521 317.247V263.352C153.521 255.135 149.432 247.455 142.612 242.863L101 214.841V268.736C101 276.954 105.089 284.633 111.908 289.226L153.521 317.247Z" fill="currentColor" />
          <path d="M410.086 169.901V116.006L288.719 197.735C277.637 205.197 270.993 217.677 270.993 231.03V283.838C270.993 290.391 273.598 296.675 278.235 301.309L326.628 349.665V342.823H326.609V255.624C326.609 245.371 331.726 235.786 340.27 230.036L399.178 190.39C405.998 185.798 410.086 178.118 410.086 169.901Z" fill="currentColor" />
          <path d="M240.084 283.847C240.084 290.4 237.479 296.685 232.842 301.319L184.448 349.675V281.066L184.372 281.014V270.984L184.448 271.035V255.634C184.448 245.384 179.334 235.801 170.795 230.051L111.908 190.397C105.089 185.805 101 178.125 101 169.907V116.013L222.358 197.735C233.44 205.197 240.084 217.677 240.084 231.03V283.847Z" fill="currentColor" />
        </svg>
        Открыть в TigerTrade
      </UiTermMenuItem>
      <UiTermMenuItem
        class="coin-action-menu__item--vataga"
        @click="onVataga"
      >
        <svg
          class="coin-action-menu__icon"
          viewBox="0 0 355 403"
          aria-hidden="true"
        >
          <path
            fill-rule="evenodd"
            clip-rule="evenodd"
            d="M351.493 115.575L192.497 389.827C187.761 397.98 179.025 403 169.571 403C160.118 403 151.381 397.98 146.646 389.827L102.54 314.031C97.7998 305.859 97.7998 295.786 102.54 287.613L261.41 13.1732C266.146 5.02021 274.882 0 284.336 0C293.789 0 302.526 5.02021 307.261 13.1732L351.409 89.1575C356.167 97.3173 356.199 107.385 351.493 115.575ZM150.031 141.846C154.723 133.678 154.696 123.639 149.96 115.496C145.225 107.353 136.497 102.339 127.052 102.335H26.4156C16.9824 102.361 8.27495 107.384 3.55473 115.523C-1.16549 123.662 -1.18612 133.688 3.50056 141.846L53.7454 229.269C58.4585 237.484 67.2271 242.554 76.7235 242.554C86.2199 242.554 94.9885 237.484 99.7016 229.269L150.031 141.846Z"
            fill="currentColor"
          />
        </svg>
        Открыть в Vataga.Terminal
      </UiTermMenuItem>
    </div>
  </Teleport>
</template>

<style lang="scss">
.coin-action-menu {
  position: fixed;
  z-index: 240;
  min-width: 180px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.45);
  overflow: hidden;
  display: flex;
  flex-direction: column;

  --ui-term-menu-item-font-size: 12px;
  --ui-term-menu-item-gap: 8px;
}

.coin-action-menu__icon {
  display: block;
}

.coin-action-menu__item--tigertrade .coin-action-menu__icon {
  color: #ff8937;
}

.coin-action-menu__item--vataga .coin-action-menu__icon {
  color: #0f8bfd;
}
</style>
