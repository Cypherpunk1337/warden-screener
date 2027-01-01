import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { DensityOpenPayload } from './density/workspaceContext'

export const useCoinActionMenu = () => {
  const menu = ref<{ x: number; y: number; payload: DensityOpenPayload } | null>(null)

  const openMenu = (event: MouseEvent, payload: DensityOpenPayload): void => {
    menu.value = { x: event.clientX, y: event.clientY, payload }
  }

  const closeMenu = (): void => {
    menu.value = null
  }

  const onDocClick = (): void => closeMenu()
  const onScroll = (): void => closeMenu()
  const onKeydown = (event: KeyboardEvent): void => {
    if (event.key === 'Escape') closeMenu()
  }

  onMounted(() => {
    document.addEventListener('click', onDocClick)
    window.addEventListener('scroll', onScroll, true)
    document.addEventListener('keydown', onKeydown)
  })

  onBeforeUnmount(() => {
    document.removeEventListener('click', onDocClick)
    window.removeEventListener('scroll', onScroll, true)
    document.removeEventListener('keydown', onKeydown)
  })

  return { menu, openMenu, closeMenu }
}
