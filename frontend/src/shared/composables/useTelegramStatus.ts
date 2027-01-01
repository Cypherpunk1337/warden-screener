import { onMounted, ref } from 'vue'
import { apiClient } from '@/shared/api/client'

export const useTelegramStatus = () => {
  const isTelegramConfigured = ref<boolean | null>(null)

  onMounted(async () => {
    try {
      const status = await apiClient.getTelegramStatus()
      isTelegramConfigured.value = status.configured
    } catch {
      isTelegramConfigured.value = null
    }
  })

  return { isTelegramConfigured }
}
