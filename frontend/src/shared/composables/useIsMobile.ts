import { readonly, ref, type Ref } from 'vue'

const MOBILE_MEDIA_QUERY = '(max-width: 760px), (pointer: coarse) and (max-height: 500px)'

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null

export const useIsMobile = (): Readonly<Ref<boolean>> => {
  if (mediaQuery === null && typeof window !== 'undefined') {
    mediaQuery = window.matchMedia(MOBILE_MEDIA_QUERY)
    isMobile.value = mediaQuery.matches
    mediaQuery.addEventListener('change', (event) => {
      isMobile.value = event.matches
    })
  }
  return readonly(isMobile)
}
