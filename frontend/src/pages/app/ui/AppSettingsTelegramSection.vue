<script setup lang="ts">
const props = defineProps<{
  isConfigured: boolean | null
}>()
</script>

<template>
  <div class="app-page__settings-section app-page__settings-section_telegram">
    <div class="app-page__settings-telegram-meta">
      <span class="app-page__settings-label">Telegram-бот</span>
      <span
        v-if="props.isConfigured"
        class="app-page__settings-telegram-value app-page__settings-tg-status app-page__settings-tg-status_linked"
      >
        <span
          class="app-page__settings-tg-dot"
          aria-hidden="true"
        />
        Настроен
      </span>
      <span
        v-else
        class="app-page__settings-telegram-value"
      >
        {{ props.isConfigured === null ? 'Статус неизвестен' : 'Не настроен' }}
      </span>
    </div>
    <p
      v-if="props.isConfigured === false"
      class="app-page__settings-tg-hint"
    >
      Чтобы получать уведомления в Telegram, задайте TELEGRAM_BOT_TOKEN и TELEGRAM_CHAT_ID в файле .env и перезапустите проект.
    </p>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__settings-tg-status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  & .app-page__settings-tg-status_linked {
    color: var(--app-success);
  }

  & .app-page__settings-tg-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--app-success);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--app-success), transparent 82%);
    flex-shrink: 0;
    animation: app-settings-tg-pulse 2.4s ease-out infinite;
  }

  & .app-page__settings-tg-hint {
    margin: 0;
    font-size: 12px;
    color: var(--app-muted);
  }
}

@keyframes app-settings-tg-pulse {
  0% {
    box-shadow:
      0 0 0 3px color-mix(in srgb, var(--app-success), transparent 82%),
      0 0 0 0 color-mix(in srgb, var(--app-success), transparent 55%);
  }

  70% {
    box-shadow:
      0 0 0 3px color-mix(in srgb, var(--app-success), transparent 82%),
      0 0 0 8px color-mix(in srgb, var(--app-success), transparent 100%);
  }

  100% {
    box-shadow:
      0 0 0 3px color-mix(in srgb, var(--app-success), transparent 82%),
      0 0 0 0 color-mix(in srgb, var(--app-success), transparent 100%);
  }
}
</style>
