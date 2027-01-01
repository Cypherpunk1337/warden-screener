import { ref } from 'vue'

export interface InfoModalContent {
  title: string
  message: string
}

const content = ref<InfoModalContent | null>(null)

export const useInfoModal = () => {
  const showInfoModal = (next: InfoModalContent): void => {
    content.value = next
  }

  const closeInfoModal = (): void => {
    content.value = null
  }

  return {
    content,
    showInfoModal,
    closeInfoModal,
  }
}
