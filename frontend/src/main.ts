import { createApp } from 'vue'
import App from './app/App.vue'
import { router } from './app/providers/router'
import { hydrateSettings, LOCAL_USER_ID } from './shared/settings'
import '@fontsource/pt-sans-narrow/400.css'
import '@fontsource-variable/manrope'
import '@fontsource/space-grotesk/500.css'
import '@fontsource/space-grotesk/600.css'
import '@fontsource/space-grotesk/700.css'
import './app/styles/main.scss'

void hydrateSettings(LOCAL_USER_ID).finally(() => {
  createApp(App).use(router).mount('#app')
})
