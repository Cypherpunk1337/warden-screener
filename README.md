# Warden Screener

Скринер криптовалют, который работает на вашем компьютере.

![Карта рынка: список монет и графики с уровнями](docs/screenshot.jpg)

- Графики с уровнями и трендовыми линиями
- Плотности в стакане
- Импульсы, крупные сделки, алгоритмы, аптики, TWAP
- Фандинг
- Раздел для скальпинга
- Алерты в браузере и Telegram

Биржи: Binance, Bybit, OKX, Gate, Bitget, KuCoin, Aster, Hyperliquid.

## Запуск

1. Установите и запустите [Docker Desktop](https://docs.docker.com/get-docker/).
2. Скачайте проект: **Code → Download ZIP** или `git clone`.
3. Откройте терминал в папке проекта и выполните:

```sh
docker compose up -d --build
```

4. Откройте http://localhost:8080.

Первый запуск занимает несколько минут. Уровни появятся примерно через 10 минут, когда загрузится история.

Остановить: `docker compose down`. Настройки и данные сохранятся.

## Настройка

Всё необязательно. Скопируйте `.env.example` в `.env`, впишите нужное и снова выполните команду запуска.

**Другие биржи.** Binance включена всегда, остальные перечислите через запятую:

```
COMPOSE_PROFILES=bybit,okx,gate,bitget,kucoin,aster,hyperliquid
```

Для одной Binance хватит 4 ГБ свободной памяти, для всех бирж нужно больше 8 ГБ.

**Telegram.** Создайте бота через [@BotFather](https://t.me/BotFather), напишите ему любое сообщение и откройте `https://api.telegram.org/bot<ТОКЕН>/getUpdates`. Там будет `chat.id`.

```
TELEGRAM_BOT_TOKEN=
TELEGRAM_CHAT_ID=
```

**Прокси.** Ускоряют загрузку истории, если включено много бирж:

```
PROXIES=http://user:pass@host:port,http://user:pass@host:port
```

## Доработка с нейросетью

Откройте папку проекта в Claude Code, Codex или Cursor и опишите, что хотите изменить. Устройство проекта для нейросети описано в [AGENTS.md](AGENTS.md).

Это не инвестиционная рекомендация, торговые решения вы принимаете сами.

## Лицензия

Пользуйтесь, меняйте и выкладывайте свои версии свободно. Продавать скринер и платный доступ к нему нельзя. Полный текст: [MIT + Commons Clause](LICENSE).

Графики: [TradingView Lightweight Charts™](https://www.tradingview.com/), Copyright © 2025 TradingView, Inc.
