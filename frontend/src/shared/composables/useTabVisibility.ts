import { onBeforeUnmount, onMounted } from 'vue'

interface UseTabVisibilityOptions {
  onResume?: () => void
  onHide?: () => void
}

export const useTabVisibility = ({ onResume, onHide }: UseTabVisibilityOptions): void => {
  const handler = (): void => {
    if (document.hidden) {
      onHide?.()
    } else {
      onResume?.()
    }
  }

  onMounted(() => {
    document.addEventListener('visibilitychange', handler)
  })

  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', handler)
  })
}
