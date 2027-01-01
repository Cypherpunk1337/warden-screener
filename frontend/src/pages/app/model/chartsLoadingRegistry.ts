import { computed, ref } from 'vue'

const loadingCount = ref(0)

export const isAnyChartLoading = computed(() => loadingCount.value > 0)

export const createChartLoadingTracker = () => {
  let registered = false

  const report = (loading: boolean): void => {
    if (loading && !registered) {
      loadingCount.value += 1
      registered = true
      return
    }
    if (!loading && registered) {
      loadingCount.value -= 1
      registered = false
    }
  }

  const release = (): void => {
    if (registered) {
      loadingCount.value -= 1
      registered = false
    }
  }

  return { report, release }
}
