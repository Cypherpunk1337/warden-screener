import type { RouteRecordRaw } from 'vue-router'
import AppPage from '@/pages/app/ui/AppPage.vue'
import { ROUTE_NAMES, ROUTE_PATHS } from '@/shared/config/routes'

export const routes: RouteRecordRaw[] = [
  {
    path: ROUTE_PATHS.app,
    name: ROUTE_NAMES.app,
    component: AppPage,
  },
  ...(import.meta.env.DEV
    ? [
        {
          path: ROUTE_PATHS.uiKit,
          name: ROUTE_NAMES.uiKit,
          component: () => import('@/pages/ui-kit/ui/UiKitPage.vue'),
        } satisfies RouteRecordRaw,
      ]
    : []),
  {
    path: '/:pathMatch(.*)*',
    redirect: ROUTE_PATHS.app,
  },
]
